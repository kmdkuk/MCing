package download

import (
	"github.com/stretchr/testify/mock"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

func newMinecraft(excludes []string) *mcingv1alpha1.Minecraft {
	return &mcingv1alpha1.Minecraft{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mc",
			Namespace: "default",
		},
		Spec: mcingv1alpha1.MinecraftSpec{
			Backup: mcingv1alpha1.Backup{
				Excludes: excludes,
			},
		},
	}
}

func expectServerState(ma *MockAgentClient, state agent.ServerState, err error) {
	var resp *agent.GetServerStateResponse
	if err == nil {
		resp = &agent.GetServerStateResponse{State: state}
	}
	ma.On("GetServerState", mock.Anything, mock.Anything, mock.Anything).Return(resp, err)
}

func expectPortForward(mk *MockKubeExecutor, err error) {
	var stopCh chan struct{}
	port := 0
	if err == nil {
		stopCh = make(chan struct{})
		port = 12345
	}
	mk.On("PortForward", "default", "mcing-test-mc-0", 9081, mock.Anything, mock.Anything).
		Return(port, stopCh, err)
}

func expectSaveOn(ma *MockAgentClient, err error) {
	var resp *agent.SaveOnResponse
	if err == nil {
		resp = &agent.SaveOnResponse{}
	}
	ma.On("SaveOn", mock.Anything, mock.Anything, mock.Anything).Return(resp, err)
}

func expectSaveOffAndFlush(ma *MockAgentClient) {
	ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).
		Return(&agent.SaveOffResponse{}, nil)
	ma.On("SaveAllFlush", mock.Anything, mock.Anything, mock.Anything).
		Return(&agent.SaveAllFlushResponse{}, nil)
}

func expectTar(mk *MockKubeExecutor, excludes []string, err error) {
	cmd := []string{"tar", "czf", "-", "-C", "/data"}
	for _, ex := range excludes {
		cmd = append(cmd, "--exclude", ex)
	}
	cmd = append(cmd, ".")
	mk.On("Exec", mock.Anything, "default", "mcing-test-mc-0", "minecraft",
		cmd, mock.Anything, mock.Anything, mock.Anything).
		Return(err)
}

func withAutoPause(mc *mcingv1alpha1.Minecraft) *mcingv1alpha1.Minecraft {
	enabled := true
	mc.Spec.AutoPause.Enabled = &enabled
	return mc
}
