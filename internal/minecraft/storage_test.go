package minecraft

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"k8s.io/apimachinery/pkg/types"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func storageUsageFunc(used int64, err error) func(
	context.Context, *proto.GetStorageUsageRequest, ...grpc.CallOption,
) (*proto.GetStorageUsageResponse, error) {
	return func(
		_ context.Context,
		_ *proto.GetStorageUsageRequest,
		_ ...grpc.CallOption,
	) (*proto.GetStorageUsageResponse, error) {
		if err != nil {
			return nil, err
		}
		return &proto.GetStorageUsageResponse{UsedBytes: used}, nil
	}
}

func Test_managerProcess_updateStorageMetric(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr bool
		want    string
	}{
		{
			name: "the series is set",
			want: `
# HELP mcing_storage_used_bytes The storage used by the files in the data volume of the Minecraft server, in bytes.
# TYPE mcing_storage_used_bytes gauge
mcing_storage_used_bytes{name="mc",namespace="ns"} 4096
`,
		},
		{name: "the series is removed on an error", err: errors.New("permission denied"), wantErr: true},
		{name: "Unimplemented is not an error", err: status.Error(codes.Unimplemented, "unknown method")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a series of an earlier operation
			m, reg := newTestServerMetrics(t)
			name := types.NamespacedName{Namespace: "ns", Name: "mc"}
			m.setStorageUsage(name, 1024)
			p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
				name:           name,
				log:            logr.Discard(),
				metrics:        m,
				storageTimeout: time.Minute,
			}
			conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
				getStorageUsageFunc: storageUsageFunc(4096, tt.err),
			}

			// When: the storage usage is updated
			err := p.updateStorageMetric(context.Background(), conn)

			// Then: the series has the new value, or is removed
			if (err != nil) != tt.wantErr {
				t.Fatalf("updateStorageMetric() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err := testutil.GatherAndCompare(reg, strings.NewReader(tt.want)); err != nil {
				t.Error(err)
			}
		})
	}
}

func Test_managerProcess_updateStorageMetric_timeout(t *testing.T) {
	// Given: a series of an earlier operation, and an agent that does not answer
	m, reg := newTestServerMetrics(t)
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}
	m.setStorageUsage(name, 1024)
	const timeout = 10 * time.Millisecond
	p := &managerProcess{ //nolint:exhaustruct_v5 // internal struct
		name:           name,
		log:            logr.Discard(),
		metrics:        m,
		storageTimeout: timeout,
	}
	start := time.Now()
	conn := &mockAgentConn{ //nolint:exhaustruct_v5 // internal struct
		getStorageUsageFunc: func(
			ctx context.Context,
			_ *proto.GetStorageUsageRequest,
			_ ...grpc.CallOption,
		) (*proto.GetStorageUsageResponse, error) {
			deadline, ok := ctx.Deadline()
			if !ok || deadline.After(time.Now().Add(timeout)) || deadline.Before(start) {
				t.Errorf("Deadline() = %v, %v, want within %v", deadline, ok, timeout)
			}
			<-ctx.Done()
			return nil, status.FromContextError(ctx.Err()).Err()
		},
	}

	// When: the storage usage is updated
	err := p.updateStorageMetric(context.Background(), conn)

	// Then: the request is given up and the series is removed
	if status.Code(err) != codes.DeadlineExceeded {
		t.Errorf("updateStorageMetric() error = %v, want code DeadlineExceeded", err)
	}
	if n, err := testutil.GatherAndCount(reg); err != nil || n != 0 {
		t.Errorf("GatherAndCount() = %d, %v, want 0", n, err)
	}
}

func Test_minecraftManager_update_storageTimeout(t *testing.T) {
	// Given: a manager with an interval
	m, _ := newTestServerMetrics(t)
	mgr := &minecraftManager{ //nolint:exhaustruct_v5 // internal struct
		interval:  time.Hour,
		log:       logr.Discard(),
		metrics:   m,
		processes: make(map[string]*managerProcess),
	}
	defer mgr.stopAll()
	name := types.NamespacedName{Namespace: "ns", Name: "mc"}

	// When: a process is started
	if err := mgr.Update(name); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	// Then: the deadline of the storage usage is half of the interval
	if got := mgr.processes[name.String()].storageTimeout; got != 30*time.Minute {
		t.Errorf("storageTimeout = %v, want %v", got, 30*time.Minute)
	}
}
