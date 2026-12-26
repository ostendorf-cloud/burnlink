// SPDX-License-Identifier: Apache-2.0

package secrets

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/ostendorf-cloud/burnlink/internal/api/gen"
	"github.com/ostendorf-cloud/burnlink/internal/problem"
	"github.com/ostendorf-cloud/burnlink/internal/store"
)

// PathRequests is the route of the request links.
const PathRequests = "/api/v1/requests"

// Inbox is what the handlers need from the store of the requests. *store.Requests is the
// production implementation.
type Inbox interface {
	Create(ctx context.Context, id string, tokenHash []byte, ttl time.Duration) error
	IsOpen(ctx context.Context, id string) (bool, error)
	Reply(ctx context.Context, id string, reply []byte) error
	Check(ctx context.Context, id string, tokenHash []byte) (ready bool, err error)
	Take(ctx context.Context, id string, tokenHash []byte) ([]byte, error)
}

var _ Inbox = (*store.Requests)(nil)

func (h *Handler) registerRequests(mux *http.ServeMux) {
	post := func(path string, next http.HandlerFunc) {
		mux.Handle("POST "+PathRequests+path, h.limited(h.unsafe(next)))
	}
	post("", h.createRequest)
	post("/{id}/reply", h.sendReply)
	post("/{id}/reply/check", h.checkReply)
	post("/{id}/reply/open", h.openReply)
	mux.Handle("HEAD "+PathRequests+"/{id}", h.limited(http.HandlerFunc(h.checkRequest)))
}

// createRequest opens a request and returns the id for the link and the token of the owner. The
// store gets the hash of the token only.
func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	var req gen.CreateRequestRequest
	if e := h.decodeBody(w, r, jsonOverhead, map[string]any{"lifetimeSeconds": &req.LifetimeSeconds}); e != nil {
		problem.Write(w, e)
		return
	}
	lifetime, e := h.lifetime(req.LifetimeSeconds)
	if e != nil {
		problem.Write(w, e)
		return
	}
	id, err := NewID()
	if err != nil {
		h.fail(w, r, "create request", err)
		return
	}
	token, err := NewID()
	if err != nil {
		h.fail(w, r, "create request", err)
		return
	}
	expiresAt := h.cfg.Now().Add(lifetime).UTC()
	if err := h.cfg.Inbox.Create(r.Context(), id, tokenHash(token), lifetime); err != nil {
		h.fail(w, r, "create request", err)
		return
	}
	writeJSON(w, http.StatusCreated, gen.CreateRequestResponse{Id: id, Token: token, ExpiresAt: expiresAt})
}

func tokenHash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// checkRequest answers whether the request still accepts a reply. It takes nothing.
func (h *Handler) checkRequest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	open, err := h.cfg.Inbox.IsOpen(r.Context(), lookupID(id))
	if err != nil {
		h.fail(w, r, "check request", err)
		return
	}
	if !open || !ValidID(id) {
		h.refuse(w, r)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// sendReply stores the one reply. The whole body is checked before the request is taken, so a
// refused body does not use it up.
func (h *Handler) sendReply(w http.ResponseWriter, r *http.Request) {
	var req gen.SendReplyRequest
	if e := h.decodeBody(w, r, h.ciphertextEnvelope(), map[string]any{"ciphertext": &req.Ciphertext}); e != nil {
		problem.Write(w, e)
		return
	}
	reply, e := h.decodeCiphertext(req.Ciphertext)
	if e != nil {
		problem.Write(w, e)
		return
	}
	id := r.PathValue("id")
	switch err := h.cfg.Inbox.Reply(r.Context(), lookupID(id), reply); {
	case errors.Is(err, store.ErrNotFound):
		h.refuse(w, r)
	case err != nil:
		h.fail(w, r, "send reply", err)
	case !ValidID(id):
		h.refuse(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// ownerCall reads the id and the token of a call of the owner. A malformed id or token is looked
// up under the dummy id, and ok is false: the caller refuses whatever it finds. It answers a body
// outside the contract itself and then returns handled.
func (h *Handler) ownerCall(w http.ResponseWriter, r *http.Request) (id string, hash []byte, ok, handled bool) {
	var req gen.ReplyTokenRequest
	if e := h.decodeBody(w, r, jsonOverhead, map[string]any{"token": &req.Token}); e != nil {
		problem.Write(w, e)
		return "", nil, false, true
	}
	id = r.PathValue("id")
	// A token has the shape of an id.
	if !ValidID(id) || !ValidID(req.Token) {
		return dummyID, tokenHash(dummyID), false, false
	}
	return id, tokenHash(req.Token), true, false
}

// checkReply answers whether the reply is there. It takes nothing.
func (h *Handler) checkReply(w http.ResponseWriter, r *http.Request) {
	id, hash, ok, handled := h.ownerCall(w, r)
	if handled {
		return
	}
	ready, err := h.cfg.Inbox.Check(r.Context(), id, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.refuse(w, r)
	case err != nil:
		h.fail(w, r, "check reply", err)
	case !ok:
		h.refuse(w, r)
	default:
		state := gen.Waiting
		if ready {
			state = gen.Ready
		}
		writeJSON(w, http.StatusOK, gen.ReplyStateResponse{State: state})
	}
}

// openReply hands the reply out and deletes it in one store operation.
func (h *Handler) openReply(w http.ResponseWriter, r *http.Request) {
	id, hash, ok, handled := h.ownerCall(w, r)
	if handled {
		return
	}
	reply, err := h.cfg.Inbox.Take(r.Context(), id, hash)
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.refuse(w, r)
	case err != nil:
		h.fail(w, r, "open reply", err)
	case !ok:
		h.refuse(w, r)
	default:
		writeJSON(w, http.StatusOK, gen.OpenReplyResponse{Ciphertext: base64.StdEncoding.EncodeToString(reply)})
	}
}
