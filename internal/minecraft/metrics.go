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

// serverMetrics holds the server metrics of all Minecraft resources.
type serverMetrics struct {
	online         *prometheus.GaugeVec
	max            *prometheus.GaugeVec
	ticksPerSecond *prometheus.GaugeVec
	storageUsed    *prometheus.GaugeVec
}

// newServerMetrics creates the server metrics and registers them to reg.
// If they are already registered, the registered ones are used.
func newServerMetrics(reg prometheus.Registerer) (*serverMetrics, error) {
	labels := []string{"name", "namespace"}
	online, err := registerGaugeVec(reg, prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "online",
			Help:      "The number of players online on the Minecraft server.",
		},
		labels,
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
		labels,
	))
	if err != nil {
		return nil, err
	}
	ticksPerSecond, err := registerGaugeVec(reg, prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Name:      "ticks_per_second",
			Help:      "The number of ticks per second of the Minecraft server.",
		},
		labels,
	))
	if err != nil {
		return nil, err
	}
	storageUsed, err := registerGaugeVec(reg, prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Name:      "storage_used_bytes",
			Help:      "The storage used by the files in the data volume of the Minecraft server, in bytes.",
		},
		labels,
	))
	if err != nil {
		return nil, err
	}
	return &serverMetrics{
		online:         online,
		max:            maxPlayers,
		ticksPerSecond: ticksPerSecond,
		storageUsed:    storageUsed,
	}, nil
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

// setPlayers records the player count of a Minecraft resource.
func (m *serverMetrics) setPlayers(name types.NamespacedName, list PlayerList) {
	m.online.WithLabelValues(name.Name, name.Namespace).Set(float64(list.Online))
	m.max.WithLabelValues(name.Name, name.Namespace).Set(float64(list.Max))
}

// setTickRate records the tick rate of a Minecraft resource.
func (m *serverMetrics) setTickRate(name types.NamespacedName, rate float64) {
	m.ticksPerSecond.WithLabelValues(name.Name, name.Namespace).Set(rate)
}

// setStorageUsage records the storage used by a Minecraft resource.
func (m *serverMetrics) setStorageUsage(name types.NamespacedName, bytes int64) {
	m.storageUsed.WithLabelValues(name.Name, name.Namespace).Set(float64(bytes))
}

// deletePlayers removes the player series of a Minecraft resource.
// It is called when the player count is unknown, so that no stale value is exported.
func (m *serverMetrics) deletePlayers(name types.NamespacedName) {
	m.online.DeleteLabelValues(name.Name, name.Namespace)
	m.max.DeleteLabelValues(name.Name, name.Namespace)
}

// deleteTickRate removes the tick rate series of a Minecraft resource.
// It is called when the tick rate is unknown, so that no stale value is exported.
func (m *serverMetrics) deleteTickRate(name types.NamespacedName) {
	m.ticksPerSecond.DeleteLabelValues(name.Name, name.Namespace)
}

// deleteStorageUsage removes the storage series of a Minecraft resource.
// It is called when the storage usage is unknown, so that no stale value is exported.
func (m *serverMetrics) deleteStorageUsage(name types.NamespacedName) {
	m.storageUsed.DeleteLabelValues(name.Name, name.Namespace)
}

// delete removes all series of a Minecraft resource.
func (m *serverMetrics) delete(name types.NamespacedName) {
	m.deletePlayers(name)
	m.deleteTickRate(name)
	m.deleteStorageUsage(name)
}
