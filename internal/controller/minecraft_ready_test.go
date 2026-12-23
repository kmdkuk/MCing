package controller

import (
	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/event"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("startedConfigHash", func() {
	DescribeTable("reading the termination message of mcing-init",
		func(statuses []corev1.ContainerStatus, wantHash string, wantOK bool) {
			// Given: a Pod with the init container statuses
			pod := &corev1.Pod{}
			pod.Status.InitContainerStatuses = statuses

			// When: the hash is read
			hash, ok := startedConfigHash(pod)

			// Then: it matches the expectation
			Expect(hash).To(Equal(wantHash))
			Expect(ok).To(Equal(wantOK))
		},
		Entry("no init container status", nil, "", false),
		Entry("another init container finished", []corev1.ContainerStatus{{
			Name:  "user-init",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: "sha256:x"}},
		}}, "", false),
		Entry("mcing-init failed", []corev1.ContainerStatus{{
			Name: constants.InitContainerName,
			State: corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Message: "sha256:x"},
			},
		}}, "", false),
		Entry("mcing-init succeeded", []corev1.ContainerStatus{{
			Name:  constants.InitContainerName,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: "sha256:x\n"}},
		}}, "sha256:x", true),
	)
})

// readinessPod returns a Pod with the containers of a server whose statuses are given.
func readinessPod(statuses ...corev1.ContainerStatus) *corev1.Pod {
	pod := &corev1.Pod{}
	pod.Name = "mcing-test-0"
	pod.Spec.Containers = []corev1.Container{
		{Name: constants.MinecraftContainerName},
		{Name: constants.AgentContainerName},
	}
	pod.Status.ContainerStatuses = statuses
	return pod
}

func startedContainer(name string, ready bool) corev1.ContainerStatus {
	return corev1.ContainerStatus{
		Name:    name,
		State:   corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
		Started: new(true),
		Ready:   ready,
	}
}

func waitingContainer(name, reason string) corev1.ContainerStatus {
	return corev1.ContainerStatus{
		Name:  name,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason}},
	}
}

func terminatedContainer(name string, exitCode int32) corev1.ContainerStatus {
	return corev1.ContainerStatus{
		Name:  name,
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: exitCode}},
	}
}

func withPodReady(pod *corev1.Pod, status corev1.ConditionStatus) *corev1.Pod {
	pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}
	return pod
}

func readyPod() *corev1.Pod {
	return withPodReady(readinessPod(
		startedContainer(constants.MinecraftContainerName, true),
		startedContainer(constants.AgentContainerName, true),
	), corev1.ConditionTrue)
}

func terminatingPod() *corev1.Pod {
	pod := readyPod()
	pod.DeletionTimestamp = new(metav1.Now())
	return pod
}

// startingPod returns a Pod whose minecraft container waits for the given reason.
func startingPod(reason string) *corev1.Pod {
	return readinessPod(
		waitingContainer(constants.MinecraftContainerName, reason),
		waitingContainer(constants.AgentContainerName, reason),
	)
}

func initTerminatedPod(exitCode int32) *corev1.Pod {
	pod := startingPod("PodInitializing")
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{
		terminatedContainer(constants.InitContainerName, exitCode),
	}
	return pod
}

func failedPod(reason string) *corev1.Pod {
	pod := readinessPod()
	pod.Status.Phase = corev1.PodFailed
	pod.Status.Reason = reason
	return pod
}

// withRestartRequest is a restart request that no Pod of these tests has started with.
func withRestartRequest(mc *mcingv1alpha1.Minecraft) *mcingv1alpha1.Minecraft {
	mc.Spec.RestartRequestedAt = new(metav1.Now())
	return mc
}

var _ = DescribeTable(
	"readyCondition with a pending restart",
	func(suspend bool, pod *corev1.Pod, wantReason, wantMessage string) {
		// Given: a Minecraft resource with a restart request and a Pod from before it
		mc := withRestartRequest(makeMinecraft("test", "default"))
		mc.Spec.Suspend = suspend

		// When: the condition is computed
		cond := readyCondition(mc, pod)

		// Then: it is False with the expected reason
		Expect(cond.Status).To(Equal(metav1.ConditionFalse))
		Expect(cond.Reason).To(Equal(wantReason))
		Expect(cond.Message).To(Equal(wantMessage))
	},
	Entry("ready Pod", false, readyPod(),
		mcingv1alpha1.ReadyReasonRestarting, "Waiting for Pod mcing-test-0 to stop so that the server restarts"),
	Entry("terminating Pod", false, terminatingPod(),
		mcingv1alpha1.ReadyReasonRestarting, "Waiting for Pod mcing-test-0 to stop so that the server restarts"),
	Entry("no Pod", false, nil,
		mcingv1alpha1.ReadyReasonPodNotFound, "Pod mcing-test-0 does not exist"),
	Entry("suspended", true, readyPod(),
		mcingv1alpha1.ReadyReasonSuspended, "The server is suspended"),
)

var _ = DescribeTable(
	"readyCondition",
	func(suspend bool, pod *corev1.Pod, wantStatus metav1.ConditionStatus, wantReason, wantMessage string) {
		// Given: a Minecraft resource and its Pod
		mc := makeMinecraft("test", "default")
		mc.Spec.Suspend = suspend

		// When: the condition is computed
		cond := readyCondition(mc, pod)

		// Then: it matches the expectation
		Expect(cond.Type).To(Equal(mcingv1alpha1.ConditionReady))
		Expect(cond.Status).To(Equal(wantStatus))
		Expect(cond.Reason).To(Equal(wantReason))
		Expect(cond.Message).To(Equal(wantMessage))
	},
	Entry("no Pod", false, nil,
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodNotFound, "Pod mcing-test-0 does not exist"),
	Entry("suspended without a Pod", true, nil,
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonSuspended, "The server is suspended"),
	Entry("suspended with a ready Pod", true, readyPod(),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonSuspended, "The server is suspended"),
	Entry("suspended with a terminating Pod", true, terminatingPod(),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonSuspended, "The server is suspended"),
	Entry("terminating Pod that is still ready", false, terminatingPod(),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodTerminating, "Pod mcing-test-0 is stopping"),
	Entry("ready Pod", false, readyPod(),
		metav1.ConditionTrue, mcingv1alpha1.ReadyReasonServerReady, "Pod mcing-test-0 is ready"),
	Entry("no container status", false, readinessPod(),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("waiting without a reason", false, startingPod(""),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("waiting in ContainerCreating", false, startingPod("ContainerCreating"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("waiting in PodInitializing", false, startingPod("PodInitializing"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("minecraft running but not started", false, readinessPod(
		corev1.ContainerStatus{
			Name:    constants.MinecraftContainerName,
			State:   corev1.ContainerState{Running: &corev1.ContainerStateRunning{}},
			Started: new(false),
		},
		startedContainer(constants.AgentContainerName, true),
	),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("mcing-agent still being created", false, readinessPod(
		startedContainer(constants.MinecraftContainerName, true),
		waitingContainer(constants.AgentContainerName, "ContainerCreating"),
	),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container mcing-agent of Pod mcing-test-0 has not started yet"),
	Entry("minecraft terminated with exit code 0", false, readinessPod(
		terminatedContainer(constants.MinecraftContainerName, 0),
		startedContainer(constants.AgentContainerName, true),
	),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("CrashLoopBackOff", false, startingPod("CrashLoopBackOff"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed,
		"Container minecraft of Pod mcing-test-0 is waiting: CrashLoopBackOff"),
	Entry("ImagePullBackOff", false, startingPod("ImagePullBackOff"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed,
		"Container minecraft of Pod mcing-test-0 is waiting: ImagePullBackOff"),
	Entry("unknown waiting reason", false, startingPod("SomethingNew"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed,
		"Container minecraft of Pod mcing-test-0 is waiting: SomethingNew"),
	Entry("init container terminated with exit code 1", false, initTerminatedPod(1),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed,
		"Container mcing-init of Pod mcing-test-0 has terminated with exit code 1"),
	Entry("init container succeeded and minecraft starting", false, initTerminatedPod(0),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodStarting,
		"Container minecraft of Pod mcing-test-0 has not started yet"),
	Entry("evicted Pod", false, failedPod("Evicted"),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed, "Pod mcing-test-0 has failed: Evicted"),
	Entry("failed Pod without a reason", false, failedPod(""),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonPodFailed, "Pod mcing-test-0 has failed"),
	Entry("all started and minecraft not ready", false, withPodReady(readinessPod(
		startedContainer(constants.MinecraftContainerName, false),
		startedContainer(constants.AgentContainerName, true),
	), corev1.ConditionFalse),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonContainerNotReady,
		"Container minecraft of Pod mcing-test-0 is not ready"),
	Entry("all containers ready but the Pod is not", false, withPodReady(readinessPod(
		startedContainer(constants.MinecraftContainerName, true),
		startedContainer(constants.AgentContainerName, true),
	), corev1.ConditionFalse),
		metav1.ConditionFalse, mcingv1alpha1.ReadyReasonContainerNotReady, "Pod mcing-test-0 is not ready"),
)

var _ = DescribeTable(
	"podStatusChanged",
	func(oldPod, newPod *corev1.Pod, want bool) {
		// Given: an update of a Pod
		e := event.UpdateEvent{ObjectOld: oldPod, ObjectNew: newPod}

		// When: the predicate checks it
		got := podStatusChanged().Update(e)

		// Then: it passes only if the controller has something to update
		Expect(got).To(Equal(want))
	},
	Entry("only the configuration hash", hashedPod("sha256:old"), hashedPod("sha256:new"), true),
	Entry("not ready to ready", startingPod(""), readyPod(), true),
	Entry("deletionTimestamp set", readyPod(), terminatingPod(), true),
	Entry("ErrImagePull to ImagePullBackOff", startingPod("ErrImagePull"), startingPod("ImagePullBackOff"), true),
	Entry("only an annotation", readyPod(), annotatedPod(readyPod()), false),
	Entry("only the message of the kubelet",
		backingOffPod("back-off 10s"), backingOffPod("back-off 20s"), false),
)

func hashedPod(hash string) *corev1.Pod {
	pod := readyPod()
	pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
		Name:  constants.InitContainerName,
		State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: hash}},
	}}
	return pod
}

func annotatedPod(pod *corev1.Pod) *corev1.Pod {
	pod.Annotations = map[string]string{"example.com/note": "changed"}
	return pod
}

func backingOffPod(message string) *corev1.Pod {
	pod := startingPod("CrashLoopBackOff")
	pod.Status.ContainerStatuses[0].State.Waiting.Message = message
	return pod
}
