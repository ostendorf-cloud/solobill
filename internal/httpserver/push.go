// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"

	"github.com/ostendorf-cloud/solobill/internal/api/gen"
	"github.com/ostendorf-cloud/solobill/internal/push"
)

// The operations of web push. A device belongs to the signed-in person, not to a business.

// GetPushConfig implements gen.StrictServerInterface.
func (a *api) GetPushConfig(context.Context, gen.GetPushConfigRequestObject) (gen.GetPushConfigResponseObject, error) {
	var out gen.GetPushConfig200JSONResponse
	if key := a.push.PublicKey(); key != "" {
		out.PublicKey = &key
	}
	return out, nil
}

// CreatePushSubscription implements gen.StrictServerInterface.
func (a *api) CreatePushSubscription(ctx context.Context, req gen.CreatePushSubscriptionRequestObject) (gen.CreatePushSubscriptionResponseObject, error) {
	b, err := body(req.Body)
	if err != nil {
		return nil, err
	}
	id, err := a.push.Subscribe(ctx, userFrom(ctx).ID, push.Subscription{
		Endpoint: b.Endpoint, P256dh: b.Keys.P256dh, Auth: b.Keys.Auth, Locale: string(b.Locale),
	})
	if err != nil {
		return nil, err
	}
	return gen.CreatePushSubscription201JSONResponse{Id: id}, nil
}

// DeletePushSubscription implements gen.StrictServerInterface.
func (a *api) DeletePushSubscription(ctx context.Context, req gen.DeletePushSubscriptionRequestObject) (gen.DeletePushSubscriptionResponseObject, error) {
	if err := a.push.Unsubscribe(ctx, userFrom(ctx).ID, req.SubscriptionId); err != nil {
		return nil, err
	}
	return gen.DeletePushSubscription204Response{}, nil
}
