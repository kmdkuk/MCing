package controller

import (
	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

var _ = DescribeTable(
	"suspendedCondition",
	func(
		annotation string, suspend, podExists bool,
		wantStatus metav1.ConditionStatus, wantReason, wantMessage string,
		wantReplicas int32,
	) {
		// Given: a Minecraft resource with the annotation, unless it is empty, and spec.suspend set
		mc := makeMinecraft("test", "default")
		mc.Generation = 3
		mc.Spec.Suspend = suspend
		if annotation != "" {
			mc.Annotations = map[string]string{"mcing.kmdkuk.com/suspend": annotation}
		}

		// When: the condition and the replicas are computed
		cond := suspendedCondition(mc, podExists)

		// Then: they follow the annotation and spec.suspend
		Expect(cond.Type).To(Equal(mcingv1alpha1.ConditionSuspended))
		Expect(cond.Status).To(Equal(wantStatus))
		Expect(cond.Reason).To(Equal(wantReason))
		Expect(cond.Message).To(Equal(wantMessage))
		Expect(cond.ObservedGeneration).To(Equal(int64(3)))
		Expect(desiredReplicas(mc, nil)).To(Equal(wantReplicas))
	},
	Entry(
		"not suspended, pod exists",
		"", false, true,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonNotSuspended,
		"The server is not suspended",
		int32(1),
	),
	Entry(
		"not suspended, no pod",
		"", false, false,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonNotSuspended,
		"The server is not suspended",
		int32(1),
	),
	Entry(
		"suspended by spec, pod exists",
		"", true, true,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonSuspending,
		"Waiting for Pod mcing-test-0 to stop (requested by spec.suspend)",
		int32(0),
	),
	Entry(
		"suspended by spec, no pod",
		"", true, false,
		metav1.ConditionTrue, mcingv1alpha1.SuspendedReasonManual,
		"The server is stopped and its StatefulSet has zero replicas",
		int32(0),
	),
	Entry(
		"suspended by annotation, pod exists",
		"true", false, true,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonSuspending,
		"Waiting for Pod mcing-test-0 to stop (requested by the annotation mcing.kmdkuk.com/suspend)",
		int32(0),
	),
	Entry(
		"suspended by annotation, no pod",
		"true", false, false,
		metav1.ConditionTrue, mcingv1alpha1.SuspendedReasonRestore,
		"The server is stopped and its StatefulSet has zero replicas",
		int32(0),
	),
	Entry(
		"suspended by both, pod exists",
		"true", true, true,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonSuspending,
		"Waiting for Pod mcing-test-0 to stop (requested by the annotation mcing.kmdkuk.com/suspend)",
		int32(0),
	),
	Entry(
		"suspended by both, no pod",
		"true", true, false,
		metav1.ConditionTrue, mcingv1alpha1.SuspendedReasonRestore,
		"The server is stopped and its StatefulSet has zero replicas",
		int32(0),
	),
	Entry(
		"annotation is not true",
		"false", false, false,
		metav1.ConditionFalse, mcingv1alpha1.SuspendedReasonNotSuspended,
		"The server is not suspended",
		int32(1),
	),
	Entry(
		"annotation is not true, suspended by spec",
		"false", true, false,
		metav1.ConditionTrue, mcingv1alpha1.SuspendedReasonManual,
		"The server is stopped and its StatefulSet has zero replicas",
		int32(0),
	),
)
