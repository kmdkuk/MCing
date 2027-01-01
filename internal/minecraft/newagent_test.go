package minecraft

import (
	"context"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/agent"
)

type recordingFactory struct {
	podIP      string
	serverName string
}

func (f *recordingFactory) New(_ context.Context, podIP, serverName string) (agent.Conn, error) {
	f.podIP = podIP
	f.serverName = serverName
	return &mockAgentConn{}, nil
}

func TestNewAgentUsesPodDNSName(t *testing.T) {
	t.Parallel()

	// Given: a running Pod of a Minecraft
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, mcingv1alpha1.AddToScheme(scheme))
	mc := &mcingv1alpha1.Minecraft{ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "ns"}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: mc.PodName(), Namespace: "ns"},
		Status:     corev1.PodStatus{PodIP: "10.0.0.1"},
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).WithStatusSubresource(pod).Build()
	f := &recordingFactory{podIP: "", serverName: ""}
	m, _ := newTestServerMetrics(t)
	p := newManagerProcess(f, c, client.ObjectKeyFromObject(mc), logr.Discard(), m, time.Minute, func() {})

	// When: the process connects to the agent
	_, err := p.newAgent(context.Background(), mc, pod)

	// Then: it dials the Pod IP and verifies the DNS name in the certificate of the agent
	require.NoError(t, err)
	require.Equal(t, "10.0.0.1", f.podIP)
	require.Equal(t, "mcing-test-0.mcing-test-headless.ns.svc", f.serverName)
}
