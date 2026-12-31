package model

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yeying-community/router/common/config"
)

func setNodePaymentTestConfig(t *testing.T, baseURL string) {
	t.Helper()
	previousURL := config.TopUpNodeURL
	previousMerchantID := config.TopUpNodeMerchantID
	previousSecret := config.TopUpNodeMerchantSecret
	config.TopUpNodeURL = baseURL
	config.TopUpNodeMerchantID = "pm_test"
	config.TopUpNodeMerchantSecret = "test-merchant-secret"
	t.Cleanup(func() {
		config.TopUpNodeURL = previousURL
		config.TopUpNodeMerchantID = previousMerchantID
		config.TopUpNodeMerchantSecret = previousSecret
	})
}

func TestCanonicalNodePaymentJSONMatchesNodeStringify(t *testing.T) {
	got, err := canonicalNodePaymentJSON(map[string]any{
		"z": []any{true, "<&>\u2028"},
		"a": map[string]any{"b": "value", "a": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"a\":{\"a\":2,\"b\":\"value\"},\"z\":[true,\"<&>\u2028\"]}"
	if got != want {
		t.Fatalf("canonical JSON = %q, want %q", got, want)
	}
}

func TestVerifyNodePaymentSignatureRejectsChangedPayload(t *testing.T) {
	body := map[string]any{"eventId": "payment.succeeded:PAY123", "amountMinor": "100"}
	request := nodePaymentRequest{MerchantID: "pm_test", Timestamp: "1792581689508", Nonce: "payment.succeeded:PAY123", Body: body}
	signature, err := nodePaymentSignature(request, "merchant-secret")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyNodePaymentSignature(request.MerchantID, request.Timestamp, request.Nonce, body, signature, "merchant-secret") {
		t.Fatal("expected valid signature")
	}
	body["amountMinor"] = "101"
	if VerifyNodePaymentSignature(request.MerchantID, request.Timestamp, request.Nonce, body, signature, "merchant-secret") {
		t.Fatal("expected changed payload to fail signature verification")
	}
}

func TestNodePaymentCreateQueryAndCancelRequests(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.Header.Get("X-Payment-Merchant") != "pm_test" {
			t.Errorf("merchant header = %q", r.Header.Get("X-Payment-Merchant"))
		}
		body := map[string]any{}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		timestamp := r.Header.Get("X-Payment-Timestamp")
		nonce := r.Header.Get("X-Payment-Nonce")
		if !VerifyNodePaymentSignature("pm_test", timestamp, nonce, body, r.Header.Get("X-Payment-Signature"), "test-merchant-secret") {
			t.Error("request signature did not verify")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case nodePaymentCreatePath:
			if body["externalOrderId"] != "order-1" || body["amountMinor"] != "1250" || body["clientType"] != "h5" || body["returnUrl"] != "https://router.example/return" {
				t.Errorf("unexpected create body: %#v", body)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"tradeNo":"PAY1","merchantId":"pm_test","externalOrderId":"order-1","amountMinor":"1250","currency":"CNY","status":"pending","paymentUrl":"https://node.example/pay"}}`))
		case nodePaymentQueryPath:
			if body["tradeNo"] != "PAY1" {
				t.Errorf("query body = %#v", body)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"tradeNo":"PAY1","merchantId":"pm_test","externalOrderId":"order-1","amountMinor":"1250","currency":"CNY","status":"paid"}}`))
		case nodePaymentCancelPath:
			if body["tradeNo"] != "PAY1" {
				t.Errorf("cancel body = %#v", body)
			}
			_, _ = w.Write([]byte(`{"code":0,"data":{"tradeNo":"PAY1","merchantId":"pm_test","externalOrderId":"order-1","amountMinor":"1250","currency":"CNY","status":"canceled"}}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)

	order := TopupOrder{Id: "order-1", Amount: 12.5, Currency: "CNY", Title: "Top up", TransactionID: "txn-1", ReturnURL: "https://router.example/return", ProviderOrderID: "PAY1"}
	db := newTopupOrderTestDB(t)
	order.UserID = "buyer"
	order.Source = TopupOrderSourceTopUpAPI
	order.ProviderName = nodePaymentProviderName
	order.ClientType = topupOrderClientTypeMobile
	order.ProviderOrderID = ""
	order.Status = TopupOrderStatusCreated
	created, err := createOrResumeNodeOrder(db, order)
	if err != nil || created.ProviderOrderID != "PAY1" || created.RedirectURL != "https://node.example/pay" {
		t.Fatalf("create result=%+v err=%v", created, err)
	}
	if _, _, err := queryNodeTrade(db, created, "PAY1", nodePaymentQueryPath, ""); TopupErrorCode(err) != TopupErrorPaymentResponseInvalid {
		t.Fatalf("expected rejection of missing paidAt, got %v", err)
	}
	canceled, _, err := queryNodeTrade(db, created, "PAY1", nodePaymentCancelPath, "")
	if err != nil || canceled.Status != TopupOrderStatusCanceled {
		t.Fatal(canceled, err)
	}
}

func TestNodePaymentCreateOmitsReturnURLForNativeAndErrorIsSanitized(t *testing.T) {
	var nativeReturnURL any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		nativeReturnURL = body["returnUrl"]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":422,"message":"secret must not escape","data":null}`))
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	order := TopupOrder{Id: "order-2", Amount: 1, Currency: "CNY", TransactionID: "txn-2", ReturnURL: "https://router.example/return"}
	body, err := buildNodePaymentCreateBody(order, "pc")
	if err != nil {
		t.Fatal(err)
	}
	err = doNodePaymentRequest(nodePaymentCreatePath, body, &nodePaymentQueryResponse{}, "create")
	if nativeReturnURL != nil {
		t.Fatalf("native returnUrl = %#v, want omitted", nativeReturnURL)
	}
	if TopupErrorCode(err) != TopupErrorPaymentCreateUpstreamFailed || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error = %v (%s), must be classified and sanitized", err, TopupErrorCode(err))
	}
}

func TestNodePaymentHTTPErrorUsesOperationSpecificCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "failure", http.StatusBadGateway)
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	err := doNodePaymentRequest(nodePaymentQueryPath, map[string]any{"tradeNo": "PAY1"}, &nodePaymentQueryResponse{}, "query")
	if TopupErrorCode(err) != TopupErrorPaymentQueryHTTPFailed {
		t.Fatalf("error code = %q, want %q", TopupErrorCode(err), TopupErrorPaymentQueryHTTPFailed)
	}
}

func TestNodeOrderEvidenceAndRefundGuard(t *testing.T) {
	order := TopupOrder{Id: "ord", Amount: 1, Currency: "CNY", ProviderOrderID: "PAY"}
	data := map[string]string{"merchantId": "pm_test", "tradeNo": "PAY", "externalOrderId": "ord", "amountMinor": "100", "currency": "CNY", "status": "paid"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": data})
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	order.UserID = "user"
	order.Source = TopupOrderSourceTopUpAPI
	order.ProviderName = nodePaymentProviderName
	order.Status = TopupOrderStatusPending
	check := func(path string) error {
		db := newTopupOrderTestDB(t)
		if err := db.Create(&order).Error; err != nil {
			t.Fatal(err)
		}
		_, _, err := queryNodeTrade(db, order, "PAY", path, "")
		return err
	}
	for _, field := range []string{"merchantId", "tradeNo", "externalOrderId", "amountMinor", "currency"} {
		prev := data[field]
		data[field] = "wrong"
		if err := check(nodePaymentQueryPath); err == nil {
			t.Errorf("accepted wrong %s", field)
		}
		data[field] = prev
	}
	for _, state := range []string{"refunded", "partially_refunded", "refund_pending", "unknown"} {
		data["status"] = state
		if err := check(nodePaymentQueryPath); err == nil {
			t.Errorf("accepted %s", state)
		}
	}
	data["status"] = "paid"
	if err := check(nodePaymentCancelPath); err == nil {
		t.Fatal("reported cancellation despite confirmed payment")
	}
}

func TestNodeObservedRefundBlocksStalePaidNotificationAndManualFulfillment(t *testing.T) {
	db := newTopupOrderTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"data":{"merchantId":"pm_test","tradeNo":"PAY","externalOrderId":"ord","currency":"CNY","amountMinor":"100","status":"refunded"}}`))
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	order := TopupOrder{Id: "ord", TransactionID: "txn", UserID: "usr", Status: TopupOrderStatusPaid, Amount: 1, Currency: "CNY", ProviderOrderID: "PAY", ProviderName: nodePaymentProviderName, Source: TopupOrderSourceTopUpAPI}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := RefreshTopupOrderStatusWithDB(db, "ord", "usr"); TopupErrorCode(err) != TopupErrorPaymentRefundReview {
		t.Fatal(err)
	}
	if _, err := ApplyTopupOrderCallbackWithDB(db, TopupOrderCallbackInput{OrderID: "ord", Status: TopupOrderStatusPaid}); TopupErrorCode(err) != TopupErrorPaymentRefundReview {
		t.Fatalf("late webhook: %v", err)
	}
	if _, _, err := FulfillTopupOrderWithDB(db, "ord"); TopupErrorCode(err) != TopupErrorPaymentRefundReview {
		t.Fatalf("manual retry: %v", err)
	}
	stored, err := GetTopupOrderByIDWithDB(db, "ord", "usr")
	if err != nil || stored.Status != TopupOrderStatusPaid || stored.RedeemedAt != 0 {
		t.Fatalf("unexpected state %s, err=%v", stored.Status, err)
	}
}

func TestNodePaymentReconciliationOnlyReplaysActiveSnapshot(t *testing.T) {
	db := newTopupOrderTestDB(t)
	previous := config.TopUpMode
	config.TopUpMode = config.TopUpModeNode
	t.Cleanup(func() { config.TopUpMode = previous })
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := calls.Add(1)
		if count == 1 {
			http.Error(w, "uncertain", 503)
			return
		}
		if count == 2 {
			w.Write([]byte(`{"code":0,"data":{"tradeNo":"PAY","merchantId":"pm_test","externalOrderId":"ord","amountMinor":"100","currency":"CNY","status":"pending","paymentUrl":"https://node.example/pay"}}`))
			return
		}
		t.Errorf("unexpected payment request %d", count)
	}))
	defer server.Close()
	setNodePaymentTestConfig(t, server.URL)
	order := TopupOrder{Id: "ord", UserID: "usr", TransactionID: "transaction", Amount: 1, Currency: "CNY", Status: "created", Source: TopupOrderSourceTopUpAPI, ProviderName: nodePaymentProviderName, CreatedAt: time.Now().Unix(), BusinessType: TopupOrderBusinessBalance}
	o, err := createOrResumeNodeOrder(db, order)
	if err != nil || o.Status != "created" || !o.QueryFailed {
		t.Fatal("lost pending checkout", err)
	}
	for _, id := range []string{"missing", "expired", "canceling"} {
		copy := o
		copy.Id, copy.TransactionID, copy.NodeIntent = id, id, id
		switch id {
		case "expired":
			copy.CreatedAt -= topupOrderPaymentTTLSeconds
		case "canceling":
			copy.NodeCancelRequested = true
		case "missing":
			copy.NodeRequest = ""
		}
		if err = db.Create(&copy).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows, err := ListTopupOrderReconcileCandidatesWithDB(db, 20, time.Now().Unix())
	if err != nil || len(rows) != 1 || rows[0].Id != o.Id {
		t.Fatalf("eligible orders=%d err=%v", len(rows), err)
	}
	recovered, err := RefreshTopupOrderStatusWithDB(db, o.Id, o.UserID)
	if err != nil || recovered.PaymentLink() == "" || recovered.ProviderOrderID != "PAY" || recovered.QueryFailed {
		t.Fatal("failed to resume checkout", err)
	}
	if _, err := ApplyTopupOrderCallbackWithDB(db, TopupOrderCallbackInput{OrderID: o.Id, Status: "paid"}); err == nil {
		t.Fatal("accepted unsigned payment update")
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}
