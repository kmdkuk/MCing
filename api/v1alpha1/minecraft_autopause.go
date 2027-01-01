package v1alpha1

// AutoPauseEnabled reports whether auto-pause is enabled. It is enabled if not set, like the default of the CRD.
func (m *Minecraft) AutoPauseEnabled() bool {
	return m.Spec.AutoPause.Enabled == nil || *m.Spec.AutoPause.Enabled
}
