package main

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/binisog/binstore/backend/pkg/config"
)

// Provider abstracts a payment gateway.
type Provider interface {
	// Initiate starts a hosted checkout and returns the URL the customer opens.
	Initiate(ctx context.Context, p Payment, c Customer, returnURL, notifyURL string) (checkoutURL, providerRef string, err error)
	// Verify asks the gateway for the authoritative status: succeeded | failed | pending.
	Verify(ctx context.Context, p Payment) (string, error)
	// Refund returns money to the customer.
	Refund(ctx context.Context, p Payment, amount float64, reason string) (string, error)
	// VerifyWebhook authenticates a webhook body and extracts our payment reference.
	VerifyWebhook(r *http.Request, body []byte) (txRef string, err error)
}

// Customer carries payer details some gateways require.
type Customer struct {
	Name, Phone, Email string
}

var errBadSignature = errors.New("invalid webhook signature")

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// Mock provider (development): a local hosted page lets you pay or fail.

type MockProvider struct{ baseURL string }

func (m MockProvider) Initiate(_ context.Context, p Payment, _ Customer, _, _ string) (string, string, error) {
	return m.baseURL + "/api/v1/payments/mock/" + p.ID, "mock_" + randomHex(8), nil
}
func (m MockProvider) Verify(_ context.Context, p Payment) (string, error) { return p.Status, nil }
func (m MockProvider) Refund(_ context.Context, _ Payment, _ float64, _ string) (string, error) {
	return "mock_refund_" + randomHex(6), nil
}
func (m MockProvider) VerifyWebhook(_ *http.Request, _ []byte) (string, error) {
	return "", errors.New("mock provider has no webhooks")
}

// ---------------------------------------------------------------------------
// Chapa — https://developer.chapa.co

type ChapaProvider struct {
	secretKey, webhookSecret, baseURL string
	http                              *http.Client
}

func NewChapa() *ChapaProvider {
	return &ChapaProvider{
		secretKey:     config.Get("CHAPA_SECRET_KEY", ""),
		webhookSecret: config.Get("CHAPA_WEBHOOK_SECRET", ""),
		baseURL:       config.Get("CHAPA_BASE_URL", "https://api.chapa.co/v1"),
		http:          &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *ChapaProvider) call(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, c.baseURL+path, rdr)
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("chapa %s: %d %s", path, resp.StatusCode, string(data))
	}
	return json.Unmarshal(data, out)
}

func splitName(n string) (string, string) {
	parts := strings.Fields(n)
	if len(parts) == 0 {
		return "BinStore", "Customer"
	}
	if len(parts) == 1 {
		return parts[0], "-"
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func (c *ChapaProvider) Initiate(ctx context.Context, p Payment, cu Customer, returnURL, notifyURL string) (string, string, error) {
	first, last := splitName(cu.Name)
	txRef := "BS-" + p.ID
	var out struct {
		Status string `json:"status"`
		Data   struct {
			CheckoutURL string `json:"checkout_url"`
		} `json:"data"`
	}
	phone := strings.TrimPrefix(cu.Phone, "+251")
	if phone != cu.Phone {
		phone = "0" + phone
	}
	err := c.call(ctx, http.MethodPost, "/transaction/initialize", map[string]any{
		"amount": fmt.Sprintf("%.2f", p.Amount), "currency": "ETB", "email": cu.Email, "first_name": first, "last_name": last,
		"phone_number": phone, "tx_ref": txRef, "callback_url": notifyURL, "return_url": returnURL,
		"customization": map[string]string{"title": "BinStore", "description": "Order " + p.OrderNumber},
	}, &out)
	if err != nil {
		return "", "", err
	}
	return out.Data.CheckoutURL, txRef, nil
}

func (c *ChapaProvider) Verify(ctx context.Context, p Payment) (string, error) {
	var out struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, "/transaction/verify/"+url.PathEscape(p.ProviderRef), nil, &out); err != nil {
		return "pending", err
	}
	switch strings.ToLower(out.Data.Status) {
	case "success":
		return "succeeded", nil
	case "failed", "cancelled":
		return "failed", nil
	}
	return "pending", nil
}

func (c *ChapaProvider) Refund(ctx context.Context, p Payment, amount float64, reason string) (string, error) {
	var out struct {
		Data struct {
			RefID string `json:"ref_id"`
		} `json:"data"`
	}
	err := c.call(ctx, http.MethodPost, "/refund/"+url.PathEscape(p.ProviderRef), map[string]any{
		"amount": fmt.Sprintf("%.2f", amount), "reason": reason, "reference": "RF-" + randomHex(6),
	}, &out)
	return out.Data.RefID, err
}

func (c *ChapaProvider) VerifyWebhook(r *http.Request, body []byte) (string, error) {
	sig := r.Header.Get("Chapa-Signature")
	if sig == "" {
		sig = r.Header.Get("x-chapa-signature")
	}
	mac := hmac.New(sha256.New, []byte(c.webhookSecret))
	mac.Write(body)
	if c.webhookSecret == "" || !hmac.Equal([]byte(sig), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		return "", errBadSignature
	}
	var ev struct {
		TxRef string `json:"tx_ref"`
	}
	_ = json.Unmarshal(body, &ev)
	return ev.TxRef, nil
}

// ---------------------------------------------------------------------------
// ArifPay — https://developer.arifpay.net (checkout session API)

type ArifPayProvider struct {
	apiKey, baseURL, beneficiaryAccount, beneficiaryBank string
	http                                                 *http.Client
}

func NewArifPay() *ArifPayProvider {
	return &ArifPayProvider{
		apiKey:             config.Get("ARIFPAY_API_KEY", ""),
		baseURL:            config.Get("ARIFPAY_BASE_URL", "https://gateway.arifpay.net"),
		beneficiaryAccount: config.Get("ARIFPAY_BENEFICIARY_ACCOUNT", ""),
		beneficiaryBank:    config.Get("ARIFPAY_BENEFICIARY_BANK", "AWINETAA"),
		http:               &http.Client{Timeout: 15 * time.Second},
	}
}

func (a *ArifPayProvider) do(ctx context.Context, method, path string, body any, out any) error {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, a.baseURL+path, rdr)
	req.Header.Set("x-arifpay-key", a.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("arifpay %s: %d %s", path, resp.StatusCode, string(data))
	}
	return json.Unmarshal(data, out)
}

func (a *ArifPayProvider) Initiate(ctx context.Context, p Payment, cu Customer, returnURL, notifyURL string) (string, string, error) {
	var out struct {
		Data struct {
			SessionID  string `json:"sessionId"`
			PaymentURL string `json:"paymentUrl"`
		} `json:"data"`
	}
	phone := strings.TrimPrefix(cu.Phone, "+")
	err := a.do(ctx, http.MethodPost, "/api/checkout/session", map[string]any{
		"cancelUrl": returnURL, "successUrl": returnURL, "errorUrl": returnURL, "notifyUrl": notifyURL,
		"phone": phone, "email": cu.Email, "nonce": p.ID, "lang": "EN",
		"paymentMethods": []string{"TELEBIRR", "AWASH", "AWASH_WALLET", "PSS", "CBE", "AMOLE", "BOA", "KACHA", "HELLOCASH", "MPESSA"},
		"expireDate":     time.Now().Add(30 * time.Minute).UTC().Format("2006-01-02T15:04:05"),
		"items":          []map[string]any{{"name": "BinStore order " + p.OrderNumber, "quantity": 1, "price": p.Amount}},
		"beneficiaries":  []map[string]any{{"accountNumber": a.beneficiaryAccount, "bank": a.beneficiaryBank, "amount": p.Amount}},
	}, &out)
	if err != nil {
		return "", "", err
	}
	return out.Data.PaymentURL, out.Data.SessionID, nil
}

func (a *ArifPayProvider) Verify(ctx context.Context, p Payment) (string, error) {
	var out struct {
		Data struct {
			TransactionStatus string `json:"transactionStatus"`
		} `json:"data"`
	}
	if err := a.do(ctx, http.MethodGet, "/api/checkout/session/"+url.PathEscape(p.ProviderRef), nil, &out); err != nil {
		return "pending", err
	}
	switch strings.ToUpper(out.Data.TransactionStatus) {
	case "SUCCESS":
		return "succeeded", nil
	case "FAILED", "CANCELLED", "EXPIRED":
		return "failed", nil
	}
	return "pending", nil
}

func (a *ArifPayProvider) Refund(ctx context.Context, p Payment, amount float64, reason string) (string, error) {
	var out struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err := a.do(ctx, http.MethodPost, "/api/checkout/session/"+url.PathEscape(p.ProviderRef)+"/refund",
		map[string]any{"amount": amount, "reason": reason}, &out)
	return out.Data.ID, err
}

// ArifPay webhooks carry the nonce we generated; authenticity is established by
// re-verifying the session status server-side (see handleWebhook).
func (a *ArifPayProvider) VerifyWebhook(_ *http.Request, body []byte) (string, error) {
	var ev struct {
		Nonce     string `json:"nonce"`
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(body, &ev); err != nil || ev.SessionID == "" {
		return "", errBadSignature
	}
	return ev.SessionID, nil
}

// ---------------------------------------------------------------------------
// TeleBirr — Ethio Telecom H5 web checkout ("fabric" API). Requests are signed
// with the merchant RSA private key (SHA256withRSA-PSS).

type TelebirrProvider struct {
	baseURL, webBaseURL, fabricAppID, appSecret, merchantAppID, shortCode string
	privateKey                                                            *rsa.PrivateKey
	publicKey                                                             *rsa.PublicKey
	http                                                                  *http.Client
}

func NewTelebirr() *TelebirrProvider {
	t := &TelebirrProvider{
		baseURL:       config.Get("TELEBIRR_BASE_URL", "https://superapp.ethiomobilemoney.et:38443/apiaccess/payment/gateway"),
		webBaseURL:    config.Get("TELEBIRR_WEB_BASE_URL", "https://superapp.ethiomobilemoney.et:38443/payment/web/paygate?"),
		fabricAppID:   config.Get("TELEBIRR_FABRIC_APP_ID", ""),
		appSecret:     config.Get("TELEBIRR_APP_SECRET", ""),
		merchantAppID: config.Get("TELEBIRR_MERCHANT_APP_ID", ""),
		shortCode:     config.Get("TELEBIRR_SHORT_CODE", ""),
		http:          &http.Client{Timeout: 20 * time.Second},
	}
	if block, _ := pem.Decode([]byte(config.Get("TELEBIRR_PRIVATE_KEY", ""))); block != nil {
		if k, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			t.privateKey, _ = k.(*rsa.PrivateKey)
		} else if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
			t.privateKey = k
		}
	}
	if block, _ := pem.Decode([]byte(config.Get("TELEBIRR_PUBLIC_KEY", ""))); block != nil {
		if k, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
			t.publicKey, _ = k.(*rsa.PublicKey)
		}
	}
	return t
}

// canonical builds the "k=v&k2=v2" string (sorted, excluding sign fields) that TeleBirr signs.
func canonical(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + fields[k]
	}
	return strings.Join(parts, "&")
}

func (t *TelebirrProvider) sign(fields map[string]string) (string, error) {
	if t.privateKey == nil {
		return "", errors.New("telebirr private key not configured")
	}
	h := sha256.Sum256([]byte(canonical(fields)))
	sig, err := rsa.SignPSS(rand.Reader, t.privateKey, crypto.SHA256, h[:], nil)
	return base64.StdEncoding.EncodeToString(sig), err
}

func (t *TelebirrProvider) post(ctx context.Context, path string, headers map[string]string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-APP-Key", t.fabricAppID)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := t.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("telebirr %s: %d %s", path, resp.StatusCode, string(data))
	}
	return json.Unmarshal(data, out)
}

func (t *TelebirrProvider) token(ctx context.Context) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := t.post(ctx, "/payment/v1/token", nil, map[string]string{"appSecret": t.appSecret}, &out)
	return out.Token, err
}

func nonce() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	return fmt.Sprintf("%x", n)
}

func (t *TelebirrProvider) signedRequest(method string, biz map[string]string) (map[string]any, error) {
	ts := fmt.Sprint(time.Now().Unix())
	fields := map[string]string{"timestamp": ts, "nonce_str": nonce(), "method": method, "version": "1.0"}
	for k, v := range biz {
		fields[k] = v
	}
	sig, err := t.sign(fields)
	if err != nil {
		return nil, err
	}
	return map[string]any{"timestamp": fields["timestamp"], "nonce_str": fields["nonce_str"], "method": method, "version": "1.0",
		"sign_type": "SHA256WithRSA", "sign": sig, "biz_content": biz}, nil
}

func (t *TelebirrProvider) Initiate(ctx context.Context, p Payment, _ Customer, returnURL, notifyURL string) (string, string, error) {
	tok, err := t.token(ctx)
	if err != nil {
		return "", "", err
	}
	merchOrderID := strings.ReplaceAll(p.ID, "-", "")
	biz := map[string]string{
		"notify_url": notifyURL, "redirect_url": returnURL, "appid": t.merchantAppID, "merch_code": t.shortCode,
		"merch_order_id": merchOrderID, "trade_type": "Checkout", "title": "BinStore " + p.OrderNumber,
		"total_amount": fmt.Sprintf("%.2f", p.Amount), "trans_currency": "ETB", "timeout_express": "30m",
		"business_type": "BuyGoods", "payee_identifier": t.shortCode, "payee_identifier_type": "04", "payee_type": "5000",
	}
	body, err := t.signedRequest("payment.preorder", biz)
	if err != nil {
		return "", "", err
	}
	var out struct {
		BizContent struct {
			PrepayID string `json:"prepay_id"`
		} `json:"biz_content"`
	}
	if err := t.post(ctx, "/payment/v1/merchant/preOrder", map[string]string{"Authorization": tok}, body, &out); err != nil {
		return "", "", err
	}
	raw := map[string]string{"appid": t.merchantAppID, "merch_code": t.shortCode, "nonce_str": nonce(),
		"prepay_id": out.BizContent.PrepayID, "timestamp": fmt.Sprint(time.Now().Unix())}
	sig, err := t.sign(raw)
	if err != nil {
		return "", "", err
	}
	q := canonical(raw) + "&sign=" + url.QueryEscape(sig) + "&sign_type=SHA256WithRSA&version=1.0&trade_type=Checkout"
	return t.webBaseURL + q, merchOrderID, nil
}

func (t *TelebirrProvider) Verify(ctx context.Context, p Payment) (string, error) {
	tok, err := t.token(ctx)
	if err != nil {
		return "pending", err
	}
	body, err := t.signedRequest("payment.queryorder", map[string]string{"appid": t.merchantAppID, "merch_code": t.shortCode, "merch_order_id": p.ProviderRef})
	if err != nil {
		return "pending", err
	}
	var out struct {
		BizContent struct {
			OrderStatus string `json:"order_status"`
		} `json:"biz_content"`
	}
	if err := t.post(ctx, "/payment/v1/merchant/queryOrder", map[string]string{"Authorization": tok}, body, &out); err != nil {
		return "pending", err
	}
	switch strings.ToUpper(out.BizContent.OrderStatus) {
	case "PAY_SUCCESS", "COMPLETED":
		return "succeeded", nil
	case "PAY_FAILED", "EXPIRED", "CANCELLED":
		return "failed", nil
	}
	return "pending", nil
}

func (t *TelebirrProvider) Refund(ctx context.Context, p Payment, amount float64, reason string) (string, error) {
	tok, err := t.token(ctx)
	if err != nil {
		return "", err
	}
	refundID := "RF" + randomHex(8)
	body, err := t.signedRequest("payment.refund", map[string]string{"appid": t.merchantAppID, "merch_code": t.shortCode,
		"merch_order_id": p.ProviderRef, "refund_request_no": refundID, "refund_reason": reason,
		"actual_amount": fmt.Sprintf("%.2f", amount), "trans_currency": "ETB"})
	if err != nil {
		return "", err
	}
	var out map[string]any
	return refundID, t.post(ctx, "/payment/v1/merchant/refund", map[string]string{"Authorization": tok}, body, &out)
}

func (t *TelebirrProvider) VerifyWebhook(_ *http.Request, body []byte) (string, error) {
	var fields map[string]string
	if err := json.Unmarshal(body, &fields); err != nil {
		return "", errBadSignature
	}
	if t.publicKey == nil {
		return "", errBadSignature
	}
	sig, err := base64.StdEncoding.DecodeString(fields["sign"])
	if err != nil {
		return "", errBadSignature
	}
	h := sha256.Sum256([]byte(canonical(fields)))
	if rsa.VerifyPSS(t.publicKey, crypto.SHA256, h[:], sig, nil) != nil {
		return "", errBadSignature
	}
	return fields["merch_order_id"], nil
}
