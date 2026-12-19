package minecraft

import (
	"errors"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/apimachinery/pkg/types"
)

const (
	metricsNamespace = "mcing"
	metricsSubsystem = "players"
)

// playerMetrics holds the player metrics of all Minecraft resources.
type playerMetrics struct {
	online *prometheus.GaugeVec
	max    *prometheus.GaugeVec
}

// newPlayerMetrics creates the player metrics and registers them to reg.
// If they are already registered, the registered ones are used.
func newPlayerMetrics(reg prometheus.Registerer) (*playerMetrics, error) {
	online, err := registerGaugeVec(reg, prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "online",
			Help:      "The number of players online on the Minecraft server.",
		},
		[]string{"name", "namespace"},
	))
	if err != nil {
		return nil, err
	}
	maxPlayers, err := registerGaugeVec(reg, prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "max",
			Help:      "The maximum number of players of the Minecraft server.",
		},
		[]string{"name", "namespace"},
	))
	if err != nil {
		return nil, err
	}
	return &playerMetrics{online: online, max: maxPlayers}, nil
}

func registerGaugeVec(reg prometheus.Registerer, g *prometheus.GaugeVec) (*prometheus.GaugeVec, error) {
	err := reg.Register(g)
	if err == nil {
		return g, nil
	}
	if are, ok := errors.AsType[prometheus.AlreadyRegisteredError](err); ok {
		if existing, ok := are.ExistingCollector.(*prometheus.GaugeVec); ok {
			return existing, nil
		}
	}
	return nil, err
}

// set records the player count of a Minecraft resource.
func (m *playerMetrics) set(name types.NamespacedName, list PlayerList) {
	m.online.WithLabelValues(name.Name, name.Namespace).Set(float64(list.Online))
	m.max.WithLabelValues(name.Name, name.Namespace).Set(float64(list.Max))
}

// delete removes the series of a Minecraft resource.
// It is called when the player count is unknown, so that no stale value is exported.
func (m *playerMetrics) delete(name types.NamespacedName) {
	m.online.DeleteLabelValues(name.Name, name.Namespace)
	m.max.DeleteLabelValues(name.Name, name.Namespace)
}
