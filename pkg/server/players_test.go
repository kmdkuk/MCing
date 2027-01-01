package server

import (
	"context"
	"errors"
	"slices"
	"testing"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func TestGetPlayerList(t *testing.T) {
	mock := &MockConsole{
		WriteFunc: func(_ string) (int, error) {
			return 1, nil
		},
		ReadFunc: func() (string, int, error) {
			return "There are 2 of a max of 20 players online: alice, bob", 1, nil
		},
	}
	s := NewAgentService(zap.NewNop(), mock, nil, nil)

	res, err := s.GetPlayerList(context.Background(), &proto.GetPlayerListRequest{})
	if err != nil {
		t.Fatalf("GetPlayerList() error = %v", err)
	}
	if res.GetOnline() != 2 || res.GetMax() != 20 || !slices.Equal(res.GetPlayers(), []string{"alice", "bob"}) {
		t.Errorf("GetPlayerList() = %v", res)
	}
}

func TestGetPlayerListError(t *testing.T) {
	mock := &MockConsole{
		WriteFunc: func(_ string) (int, error) {
			return 0, errors.New("write error")
		},
		ReadFunc: nil,
	}
	s := NewAgentService(zap.NewNop(), mock, nil, nil)

	if _, err := s.GetPlayerList(context.Background(), &proto.GetPlayerListRequest{}); err == nil {
		t.Error("GetPlayerList() error = nil, want error")
	}
}
