package controller

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/constants"
)

// NewCacheOptions returns the options of the cache of the manager. They keep the Secrets of other applications
// out of the memory of the controller.
//
// In certNamespace, the namespace of the controller, every Secret is cached, because cert-manager and
// administrators create Secrets there. In the other namespaces, only those with the label of the controller are.
// certNamespace must not be empty, because that means all namespaces.
func NewCacheOptions(certNamespace string) cache.Options {
	return cache.Options{
		ByObject: map[client.Object]cache.ByObject{
			&corev1.Secret{}: {
				Namespaces: map[string]cache.Config{
					certNamespace:       {},
					cache.AllNamespaces: {LabelSelector: managedSecretSelector()},
				},
			},
		},
	}
}

// managedSecretSelector selects the Secrets that the controller creates.
// Every Secret that it creates outside its own namespace must have this label, or its changes are not seen.
func managedSecretSelector() labels.Selector {
	return labels.SelectorFromSet(labels.Set{constants.LabelAppCreatedBy: constants.ControllerName})
}

// secretClient reads a Secret from the API server when it is not in the cache.
//
// The cache has only the Secrets selected by NewCacheOptions. Without this, a Secret without the label,
// such as one created by an earlier version or by someone else, looks missing, and creating it fails forever.
type secretClient struct {
	client.Client

	live client.Reader
}

// Get implements client.Reader.
func (c *secretClient) Get(
	ctx context.Context,
	key client.ObjectKey,
	obj client.Object,
	opts ...client.GetOption,
) error {
	err := c.Client.Get(ctx, key, obj, opts...)
	if _, ok := obj.(*corev1.Secret); ok && apierrors.IsNotFound(err) {
		return c.live.Get(ctx, key, obj, opts...)
	}
	return err
}
