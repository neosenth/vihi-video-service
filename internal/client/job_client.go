package client

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect"
	jobv1 "git.xsenth.com/neosenth/vihi-gen-go/job/v1"
	"git.xsenth.com/neosenth/vihi-gen-go/job/v1/jobv1connect"
)

// JobClient validates job post reservations via job-service internal RPC.
type JobClient struct {
	client      jobv1connect.InternalJobServiceClient
	serviceName string
}

type JobClientConfig struct {
	BaseURL     string
	Timeout     time.Duration
	ServiceName string
}

func NewJobClient(cfg JobClientConfig) *JobClient {
	httpClient := &http.Client{
		Timeout: cfg.Timeout,
	}
	return &JobClient{
		client: jobv1connect.NewInternalJobServiceClient(
			httpClient,
			cfg.BaseURL,
			connect.WithGRPC(),
		),
		serviceName: cfg.ServiceName,
	}
}

func (c *JobClient) ValidateJobPostReservation(ctx context.Context, reservationID string) (bool, string, int64, error) {
	req := connect.NewRequest(&jobv1.ValidateJobPostReservationRequest{
		ReservationId: reservationID,
	})
	req.Header().Set("X-Service-Name", c.serviceName)

	resp, err := c.client.ValidateJobPostReservation(ctx, req)
	if err != nil {
		return false, "", 0, fmt.Errorf("validate job post reservation: %w", err)
	}
	return resp.Msg.GetValid(), resp.Msg.GetUserId(), resp.Msg.GetExpiresAt(), nil
}
