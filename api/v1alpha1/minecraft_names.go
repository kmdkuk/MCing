package v1alpha1

import (
	"fmt"

	"github.com/kmdkuk/mcing/pkg/constants"
)

// PrefixedName returns the prefixed name.
func (m *Minecraft) PrefixedName() string {
	return "mcing-" + m.Name
}

// PodName returns the pod name.
func (m *Minecraft) PodName() string {
	return m.PrefixedName() + "-0"
}

// DataClaimName returns the name of the PersistentVolumeClaim that the server mounts at /data.
// Unless the user names an existing claim, the StatefulSet creates it and names it after its claim template and Pod.
func (m *Minecraft) DataClaimName() string {
	if m.Spec.ExistingDataClaimName != nil {
		return *m.Spec.ExistingDataClaimName
	}
	return constants.DataVolumeName + "-" + m.PodName()
}

// HeadlessServiceName returns the headless service name.
func (m *Minecraft) HeadlessServiceName() string {
	return m.PrefixedName() + "-headless"
}

// AgentDNSName returns the DNS name of the Pod in the headless Service.
// The certificate of mcing-agent has this name, and mcing-controller verifies it.
func (m *Minecraft) AgentDNSName() string {
	return fmt.Sprintf("%s.%s.%s.svc", m.PodName(), m.HeadlessServiceName(), m.Namespace)
}

// AgentTLSSecretName returns the name of the Secret that has the certificate of mcing-agent.
func (m *Minecraft) AgentTLSSecretName() string {
	return m.PrefixedName() + "-agent-tls"
}

// RconSecretName returns the RCON secret name.
func (m *Minecraft) RconSecretName() string {
	if m.Spec.RconPasswordSecretName != nil {
		return *m.Spec.RconPasswordSecretName
	}
	return m.PrefixedName() + "-rcon-password"
}

// GetExternalServerName returns the external server name for mc-router annotation.
// If ExternalHostname is set, it returns that value.
// Otherwise, it generates FQDN as <name>.<namespace>.<defaultDomain>.
func (m *Minecraft) GetExternalServerName(defaultDomain string) string {
	if m.Spec.ExternalHostname != nil && *m.Spec.ExternalHostname != "" {
		return *m.Spec.ExternalHostname
	}
	return fmt.Sprintf("%s.%s.%s", m.Name, m.Namespace, defaultDomain)
}
