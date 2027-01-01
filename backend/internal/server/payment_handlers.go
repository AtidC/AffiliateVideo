package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/AtidC/AffiliateVideo/backend/internal/platform/logger"
	"github.com/AtidC/AffiliateVideo/backend/internal/domain"
	"github.com/AtidC/AffiliateVideo/backend/internal/usecase/payment"
)

type createPromptPayRequest struct {
	AmountSatang   int64  `json:"amountSatang"`
	IdempotencyKey string `json:"idempotencyKey"`
}

func (s *Server) handleCreatePromptPay(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.payments == nil || !s.payments.IsConfigured() {
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Omise PromptPay")
		return
	}
	var req createPromptPayRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
		return
	}
	intent, err := s.payments.CreatePromptPayTopup(
		r.Context(),
		userID,
		domain.Satang(req.AmountSatang),
		req.IdempotencyKey,
	)
	if err != nil {
		writePaymentError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, intent)
}

func (s *Server) handleGetPayment(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.payments == nil || !s.payments.IsConfigured() {
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Omise PromptPay")
		return
	}
	intent, err := s.payments.GetAndSync(r.Context(), userID, r.PathValue("id"))
	if err != nil {
		writePaymentError(w, r, err)
		return
	}
	if intent.Status == "succeeded" {
		s.markUserPaid(userID)
	}
	writeJSON(w, http.StatusOK, intent)
}

func (s *Server) handleOmiseWebhook(w http.ResponseWriter, r *http.Request) {
	if s.payments == nil || !s.payments.IsConfigured() {
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "Omise webhook not configured")
		return
	}
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "failed to read webhook body")
		return
	}
	if s.payments.HasWebhookSecret() {
		sig := r.Header.Get("Omise-Signature")
		ts := r.Header.Get("Omise-Signature-Timestamp")
		if !s.payments.VerifyWebhookSignature(sig, ts, payload) {
			writeError(w, http.StatusUnauthorized, "invalid_signature", "invalid webhook signature")
			return
		}
	}
	var event struct {
		Key  string `json:"key"`
		Data struct {
			Object string `json:"object"`
			ID     string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "invalid webhook JSON")
		return
	}
	if event.Key == "charge.complete" || (event.Data.Object == "charge" && strings.TrimSpace(event.Data.ID) != "") {
		intent, _, err := s.payments.HandleOmiseWebhook(r.Context(), event.Data.ID)
		if err != nil {
			writePaymentError(w, r, err)
			return
		}
		if intent.Status == "succeeded" {
			s.markUserPaid(intent.UserID)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"received": true,
			"status":   intent.Status,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true})
}

func (s *Server) handleSimulatePayment(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized", "X-User-ID header is required")
		return
	}
	if s.payments == nil || !s.payments.IsMock() {
		writeError(w, http.StatusForbidden, "mock_disabled", "simulate ใช้ได้เฉพาะในโหมด mock เท่านั้น")
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if r.Body != nil {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			writeError(w, http.StatusBadRequest, "invalid_request", "invalid JSON body")
			return
		}
	}
	intent, err := s.payments.SimulatePayment(r.Context(), userID, r.PathValue("id"), req.Status)
	if err != nil {
		writePaymentError(w, r, err)
		return
	}
	if intent.Status == "succeeded" {
		s.markUserPaid(userID)
	}
	writeJSON(w, http.StatusOK, intent)
}

func writePaymentError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, payment.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable, "provider_not_configured", "ยังไม่ได้ตั้งค่า Omise PromptPay")
	case errors.Is(err, payment.ErrInvalidAmount):
		writeError(w, http.StatusUnprocessableEntity, "invalid_amount", "จำนวนเงินต้องอยู่ระหว่าง ฿100 ถึง ฿150,000")
	case errors.Is(err, payment.ErrInvalidOutcome):
		writeError(w, http.StatusBadRequest, "invalid_request", "status ต้องเป็น successful, failed หรือ expired")
	case errors.Is(err, payment.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "ไม่พบรายการชำระเงิน")
	case errors.Is(err, payment.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "ไม่มีสิทธิ์เข้าถึงรายการชำระเงินนี้")
	case errors.Is(err, payment.ErrDuplicateKey):
		writeError(w, http.StatusConflict, "duplicate_key", "รายการชำระเงินซ้ำ")
	default:
		logger.RecordError(r.Context(), err)
		writeError(w, http.StatusBadGateway, "provider_error", "เชื่อมต่อระบบชำระเงินไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
}
