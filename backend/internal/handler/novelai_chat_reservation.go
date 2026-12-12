package handler

import (
	"context"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// A personal hold belongs to one attempt. A team lease belongs to the whole
// request, but its reserved amount belongs to the current attempt only.
type novelAIChatReservation struct {
	personal *service.InflightReservation
	team     *service.TeamRequest
	err      error
}

func (r *novelAIChatReservation) reserve(ctx context.Context, h *OpenAIGatewayHandler, key *service.APIKey, sub *service.UserSubscription, amount float64) error {
	r.personal, r.err = h.billingCacheService.ReserveFixedCharge(ctx, key.User, key, key.Group, sub, amount)
	if r.err == nil && amount > 0 && key.TeamID != nil && (h.cfg == nil || h.cfg.RunMode != config.RunModeSimple) {
		r.team = service.TeamRequestFromContext(ctx)
	}
	return r.err
}

// Deferred before forwarding, so a transport panic also returns the personal
// hold. A partial delivery still needs the original hold for usage recording.
func (r *novelAIChatReservation) finish(ctx context.Context, result *service.OpenAIForwardResult, forwardErr error) {
	if result != nil && result.ImageCount > 0 {
		return
	}
	r.personal.HandlerDone()
	r.personal = nil
	var failover *service.UpstreamFailoverError
	if r.team != nil && (service.IsOpenAIInitialAdmissionRejection(forwardErr) || errors.As(forwardErr, &failover)) {
		// A free retry skips ReserveFixedCharge. Clear the previous amount
		// before reselection, keeping the same lease for the next account.
		r.err = r.team.Reserve(ctx, 0)
	}
}
