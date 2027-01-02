package v1alpha1

import "github.com/kmdkuk/mcing/pkg/constants"

// RestoreLocked returns whether a restore holds the server stopped with its annotation.
func (m *Minecraft) RestoreLocked() bool {
	return m.Annotations[constants.AnnotationSuspend] == "true"
}
