package kube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/tools/remotecommand"
	"k8s.io/client-go/transport/spdy"
)

// Executor abstracts Kubernetes operations.
type Executor interface {
	PortForward(
		ctx context.Context,
		namespace, podName string,
		remotePort int,
		out, errOut io.Writer,
	) (int, chan struct{}, error)
	Exec(
		ctx context.Context,
		namespace, podName, container string,
		cmd []string,
		stdin io.Reader,
		out, errOut io.Writer,
	) error
}

// DefaultExecutor implements Executor.
type DefaultExecutor struct {
	Clientset  kubernetes.Interface
	RestConfig *rest.Config
}

// PortForward establishes a port forwarding session to a pod.
// It returns the local port, a stop channel to close the connection, and an error.
// The caller must close the stop channel exactly once when it no longer needs the connection.
// If ctx is done before the connection is ready, it gives up and returns ctx.Err().
func (e *DefaultExecutor) PortForward(
	ctx context.Context,
	namespace string,
	podName string,
	remotePort int,
	outStream, errStream io.Writer,
) (int, chan struct{}, error) {
	req := e.Clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Namespace(namespace).
		Name(podName).
		SubResource("portforward")

	transport, upgrader, err := spdy.RoundTripperFor(e.RestConfig)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to create round tripper: %w", err)
	}

	stopCh := make(chan struct{}, 1)
	readyCh := make(chan struct{})
	// Use a strings.Builder if outStream is nil, as portforward requires a writer
	// but we might not capture it in the caller.
	// Actually, portforward.New requires a non-nil Writer for out.
	var out io.Writer
	if outStream == nil {
		out = new(strings.Builder)
	} else {
		out = outStream
	}

	var errOut io.Writer
	if errStream == nil {
		errOut = new(strings.Builder)
	} else {
		errOut = errStream
	}

	pf, err := portforward.New(
		spdy.NewDialer(upgrader, &http.Client{Transport: transport}, "POST", req.URL()),
		[]string{fmt.Sprintf("0:%d", remotePort)},
		stopCh,
		readyCh,
		out,
		errOut,
	)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to create port forwarder: %w", err)
	}

	// The caller owns stopCh and closes it exactly once. This goroutine never closes it,
	// so that a broken connection does not cause a second close in the caller.
	errCh := make(chan error, 1)
	go func() {
		errCh <- pf.ForwardPorts()
	}()

	select {
	case <-readyCh:
	case <-ctx.Done():
		// errCh is buffered, so the ForwardPorts goroutine exits without a reader.
		close(stopCh)
		return 0, nil, fmt.Errorf("port forwarding was cancelled: %w", ctx.Err())
	case forwardErr := <-errCh:
		if forwardErr == nil {
			forwardErr = errors.New("port forwarding ended before it was ready")
		}
		return 0, nil, fmt.Errorf("failed to forward ports: %w", forwardErr)
	}

	go func() {
		if forwardErr := <-errCh; forwardErr != nil {
			fmt.Fprintf(errOut, "PortForward error: %v\n", forwardErr)
		}
	}()

	ports, err := pf.GetPorts()
	if err != nil {
		close(stopCh)
		return 0, nil, fmt.Errorf("failed to get ports: %w", err)
	}
	if len(ports) == 0 {
		close(stopCh)
		return 0, nil, errors.New("failed to get forwarded ports")
	}

	return int(ports[0].Local), stopCh, nil
}

// Exec executes a command in a specific container of a pod.
func (e *DefaultExecutor) Exec(
	ctx context.Context,
	namespace string,
	podName string,
	containerName string,
	cmd []string,
	stdin io.Reader,
	stdout io.Writer,
	stderr io.Writer,
) error {
	req := e.Clientset.CoreV1().RESTClient().Post().
		Resource("pods").
		Name(podName).
		Namespace(namespace).
		SubResource("exec")

	req.VersionedParams(&corev1.PodExecOptions{
		Container: containerName,
		Command:   cmd,
		Stdin:     stdin != nil,
		Stdout:    stdout != nil,
		Stderr:    stderr != nil,
		TTY:       false,
	}, scheme.ParameterCodec)

	exec, err := remotecommand.NewSPDYExecutor(e.RestConfig, "POST", req.URL())
	if err != nil {
		return err
	}

	return exec.StreamWithContext(ctx, remotecommand.StreamOptions{
		Stdin:             stdin,
		Stdout:            stdout,
		Stderr:            stderr,
		Tty:               false,
		TerminalSizeQueue: nil,
	})
}
