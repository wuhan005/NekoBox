package route

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"

	"github.com/wuhan005/NekoBox/internal/conf"
	"github.com/wuhan005/NekoBox/internal/db"
	"github.com/wuhan005/NekoBox/internal/dbutil"
	"github.com/wuhan005/NekoBox/internal/response"
)

type creemTestTransport func(*http.Request) (*http.Response, error)

func (f creemTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestSubscriptionCheckoutAndCreemWebhook(t *testing.T) {
	database, _ := dbutil.NewTestDB(t, &db.User{}, &db.Subscription{}, &db.SubscriptionOrder{}, &db.UserSubscription{}, &db.SubscriptionRefund{}, &db.SubscriptionFeature{})
	users, creem, app, captcha, recaptcha, redis, transport := db.Users, conf.Creem, conf.App, conf.Captcha, conf.Recaptcha, conf.Redis, creemTransport
	subscriptions, subscriptionOrders, userSubscriptions, subscriptionFeatures := db.Subscriptions, db.SubscriptionOrders, db.UserSubscriptions, db.SubscriptionFeatures
	subscriptionRefunds := db.SubscriptionRefunds
	systemSettings := db.SystemSettings
	t.Cleanup(func() {
		db.Users, conf.Creem, conf.App, conf.Captcha, conf.Recaptcha, conf.Redis, creemTransport = users, creem, app, captcha, recaptcha, redis, transport
		db.Subscriptions, db.SubscriptionOrders, db.UserSubscriptions, db.SubscriptionFeatures = subscriptions, subscriptionOrders, userSubscriptions, subscriptionFeatures
		db.SubscriptionRefunds = subscriptionRefunds
		db.SystemSettings = systemSettings
	})
	db.Users = db.NewUsersStore(database)
	db.Subscriptions = db.NewSubscriptionsStore(database)
	db.SubscriptionOrders = db.NewSubscriptionOrdersStore(database)
	db.UserSubscriptions = db.NewUserSubscriptionsStore(database)
	db.SubscriptionRefunds = db.NewSubscriptionRefundsStore(database)
	db.SubscriptionFeatures = db.NewSubscriptionFeaturesStore(database)
	db.SystemSettings = &memorySystemSettings{}
	conf.Creem = conf.CreemConfig{APIKey: "creem_test_mock", WebhookSecret: "test-secret"}
	conf.App.ExternalURL = "https://box.example.test"
	ctx := context.Background()
	require.NoError(t, db.Subscriptions.SeedNekoPass(ctx))
	plan, err := db.Subscriptions.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodMonth)
	require.NoError(t, err)
	productID, otherProductID := "prod_pass", "prod_other"
	const priceCents = 1250
	otherPlan := db.Subscription{
		Code: "other_plan", Period: db.SubscriptionPeriodMonth, Name: "Other Plan", CreemProductID: otherProductID, Enabled: true,
		PriceCents: 250, Currency: "EUR",
	}
	require.NoError(t, database.Create(&otherPlan).Error)
	const extraFeature = "extra_feature"
	const extraFeatureValue = `{"limit":12,"modes":["compact","expanded"],"active":false}`
	for _, feature := range []db.SubscriptionFeature{
		{SubscriptionID: plan.ID, FeatureKey: extraFeature, Value: datatypes.JSON(extraFeatureValue)},
		{SubscriptionID: plan.ID, FeatureKey: "nullable_feature", Value: datatypes.JSON("null")},
		{SubscriptionID: otherPlan.ID, FeatureKey: extraFeature, Value: datatypes.JSON(`"basic"`)},
	} {
		require.NoError(t, db.SubscriptionFeatures.CreateIfNotExist(ctx, feature))
	}
	require.NoError(t, database.Create(&db.Subscription{
		Code: db.NekoPassCode, Period: "week", Name: "Unsupported billing period", Currency: "USD", PriceCents: priceCents,
	}).Error)

	verifier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(verifier.Close)
	conf.Captcha.Type, conf.Recaptcha.VerifyURL, conf.Redis.Addr = "recaptcha", verifier.URL, ""

	user := db.User{Domain: "pass-owner", Email: "pass@example.test", Password: "test-password"}
	user.EncodePassword()
	require.NoError(t, database.Create(&user).Error)
	references := map[string]string{}
	expectedProduct, billingType := productID, "onetime"
	expectedUnits := 1
	creemPriceCents, creemCurrency := int64(priceCents), "USD"
	var unavailableMethod string
	checkoutSeq := 0
	checkoutResponses := map[string]string{}
	creemTransport = creemTestTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "test-api.creem.io", r.URL.Host)
		require.Equal(t, conf.Creem.APIKey, r.Header.Get("x-api-key"))
		if r.Method == unavailableMethod {
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
		}
		var body string
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/products/" + expectedProduct:
			body = fmt.Sprintf(`{"id":%q,"billing_type":%q,"price":%d,"currency":%q}`,
				expectedProduct, billingType, creemPriceCents, creemCurrency)
		case "POST /v1/checkouts":
			var input struct {
				RequestID  string            `json:"request_id"`
				ProductID  string            `json:"product_id"`
				Units      int               `json:"units"`
				SuccessURL string            `json:"success_url"`
				Metadata   map[string]string `json:"metadata"`
			}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&input))
			require.NotEmpty(t, input.RequestID)
			require.Equal(t, expectedProduct, input.ProductID)
			require.Equal(t, expectedUnits, input.Units)
			require.Equal(t, "https://box.example.test/pass?checkout=returned", input.SuccessURL)
			reference := input.Metadata["nekobox_reference"]
			require.True(t, strings.HasPrefix(reference, strconv.FormatUint(uint64(user.ID), 10)+"."))
			references[input.ProductID] = reference
			checkoutSeq++
			body = fmt.Sprintf(`{"id":"ch_test_%d","status":"pending","request_id":%q,"checkout_url":"https://checkout.creem.io/test"}`,
				checkoutSeq, input.RequestID)
		case "GET /v1/checkouts":
			checkoutID := r.URL.Query().Get("checkout_id")
			respBody, ok := checkoutResponses[checkoutID]
			if !ok {
				return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
			}
			body = respBody
		default:
			return nil, fmt.Errorf("unexpected Creem request %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})

	router, err := New(database, nil)
	require.NoError(t, err)
	send := func(method, path, sessionID, body, signature string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if sessionID != "" {
			r.Header.Set("Authorization", "Token "+sessionID)
		}
		if signature != "" {
			r.Header.Set("creem-signature", signature)
		}
		router.ServeHTTP(w, r)
		return w
	}
	const checkoutPath = "/api/subscription/checkout"
	const webhookPath = "/api/webhook/creem"
	const passCheckoutBody = `{"code":"neko_pass","period":"month"}`
	require.Equal(t, http.StatusUnauthorized, send(http.MethodPost, checkoutPath, "", passCheckoutBody, "").Code)
	signIn := send(http.MethodPost, "/api/auth/sign-in", "", `{"email":"pass@example.test","password":"test-password","captcha":"test"}`, "")
	require.Equal(t, http.StatusOK, signIn.Code, signIn.Body.String())
	var auth struct{ Data response.SignIn }
	require.NoError(t, json.Unmarshal(signIn.Body.Bytes(), &auth))
	require.Equal(t, http.StatusBadRequest, send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{}`, "").Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"neko_pass","period":"week"}`, "").Code)
	for _, invalidUnits := range []string{
		`{"code":"neko_pass","period":"month","units":0}`,
		`{"code":"neko_pass","period":"month","units":-1}`,
		`{"code":"neko_pass","period":"month","units":13}`,
		`{"code":"neko_pass","period":"year","units":2}`,
	} {
		w := send(http.MethodPost, checkoutPath, auth.Data.SessionID, invalidUnits, "")
		require.Equal(t, http.StatusBadRequest, w.Code, invalidUnits)
		require.JSONEq(t, `{"error":400,"msg":"购买数量无效"}`, w.Body.String())
	}
	require.Equal(t, http.StatusServiceUnavailable, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)
	require.NoError(t, database.Model(&plan).
		Updates(map[string]any{"creem_product_id": productID, "enabled": true, "price_cents": 0}).Error)
	require.Equal(t, http.StatusServiceUnavailable, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)
	require.NoError(t, database.Model(&plan).
		Updates(map[string]any{"price_cents": priceCents, "currency": "USD"}).Error)
	require.Equal(t, http.StatusNotFound, send(http.MethodGet, "/api/subscription/plans/missing", "", "", "").Code)
	getPlan := func() response.SubscriptionPlan {
		w := send(http.MethodGet, "/api/subscription/plans/neko_pass", "", "", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var body struct{ Data response.SubscriptionPlan }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body.Data
	}
	monthlyPrice := response.SubscriptionPrice{Period: "month", Enabled: true, Currency: "USD", PriceCents: priceCents, MaxUnits: 12}
	yearlyPrice := response.SubscriptionPrice{Period: "year", Currency: "CNY", PriceCents: 9900, MaxUnits: 1}
	require.Equal(t, response.SubscriptionPlan{Code: db.NekoPassCode, Prices: []response.SubscriptionPrice{monthlyPrice, yearlyPrice}}, getPlan())
	conf.Creem.WebhookSecret = ""
	monthlyPrice.Enabled = false
	require.Equal(t, response.SubscriptionPlan{Code: db.NekoPassCode, Prices: []response.SubscriptionPrice{monthlyPrice, yearlyPrice}}, getPlan())
	require.Equal(t, http.StatusServiceUnavailable, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)
	require.Equal(t, http.StatusServiceUnavailable, send(http.MethodPost, webhookPath, "", `{}`, "").Code)
	conf.Creem.WebhookSecret = "test-secret"
	require.Equal(t, http.StatusServiceUnavailable,
		send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"neko_pass","period":"year"}`, "").Code)

	creemPriceCents++
	require.Equal(t, http.StatusBadGateway, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)
	creemPriceCents, creemCurrency = priceCents, "EUR"
	require.Equal(t, http.StatusBadGateway, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)
	creemCurrency = "USD"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		unavailableMethod = method
		w := send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "")
		require.Equal(t, http.StatusBadGateway, w.Code, w.Body.String())
		require.JSONEq(t, `{"error":502,"msg":"暂时无法打开付款页面，请稍后再试"}`, w.Body.String())
	}
	unavailableMethod = ""
	checkout := send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "")
	require.Equal(t, http.StatusOK, checkout.Code, checkout.Body.String())
	var checkoutResp struct{ Data response.SubscriptionCheckout }
	require.NoError(t, json.Unmarshal(checkout.Body.Bytes(), &checkoutResp))
	require.Equal(t, "https://checkout.creem.io/test", checkoutResp.Data.URL)
	require.NotEmpty(t, checkoutResp.Data.OrderID)
	firstOrderID := checkoutResp.Data.OrderID

	expectedUnits = 3
	multiUnitCheckout := send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"neko_pass","period":"month","units":3}`, "")
	require.Equal(t, http.StatusOK, multiUnitCheckout.Code, multiUnitCheckout.Body.String())
	var multiUnitResp struct{ Data response.SubscriptionCheckout }
	require.NoError(t, json.Unmarshal(multiUnitCheckout.Body.Bytes(), &multiUnitResp))
	multiUnitOrderID := multiUnitResp.Data.OrderID
	expectedUnits = 1

	// Orders listing & on-demand Creem sync (expired & completed).
	require.Equal(t, http.StatusUnauthorized, send(http.MethodGet, "/api/subscription/orders", "", "", "").Code)
	require.Equal(t, http.StatusNotFound, send(http.MethodPost, "/api/subscription/orders/missing/sync", auth.Data.SessionID, "", "").Code)

	ordersRes := send(http.MethodGet, "/api/subscription/orders", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, ordersRes.Code, ordersRes.Body.String())
	var orderList struct{ Data response.SubscriptionOrderList }
	require.NoError(t, json.Unmarshal(ordersRes.Body.Bytes(), &orderList))
	require.Len(t, orderList.Data.Orders, 2)
	require.Equal(t, multiUnitOrderID, orderList.Data.Orders[0].ID)
	require.Equal(t, "pending", orderList.Data.Orders[0].Status)
	require.Equal(t, 3, orderList.Data.Orders[0].Units)
	require.Equal(t, "https://checkout.creem.io/test", orderList.Data.Orders[0].CheckoutURL)

	checkoutResponses["ch_test_1"] = `{"id":"ch_test_1","status":"expired"}`
	syncExpired := send(http.MethodPost, "/api/subscription/orders/"+firstOrderID+"/sync", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, syncExpired.Code, syncExpired.Body.String())
	var syncedOrder struct{ Data response.SubscriptionOrder }
	require.NoError(t, json.Unmarshal(syncExpired.Body.Bytes(), &syncedOrder))
	require.Equal(t, "expired", syncedOrder.Data.Status)
	require.Empty(t, syncedOrder.Data.CheckoutURL)
	billingType = "recurring"
	require.Equal(t, http.StatusBadGateway, send(http.MethodPost, checkoutPath, auth.Data.SessionID, passCheckoutBody, "").Code)

	// CNY display price with separate USD Creem settlement price.
	billingType = "onetime"
	yearlyPlan, err := db.Subscriptions.GetByCodeAndPeriod(ctx, db.NekoPassCode, db.SubscriptionPeriodYear)
	require.NoError(t, err)

	require.NoError(t, db.Subscriptions.LinkCreemProduct(ctx, yearlyPlan.ID, db.LinkCreemProductOptions{
		ProductID: "prod_pass_year", Currency: "USD", PriceCents: 1482, Enable: true,
	}))

	expectedProduct, creemPriceCents, creemCurrency = "prod_pass_year", 1482, "USD"
	require.Equal(t, response.SubscriptionPrice{Period: "year", Enabled: true, Currency: "CNY", PriceCents: 9900, MaxUnits: 1}, getPlan().Prices[1])

	yearlyCheckout := send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"neko_pass","period":"year"}`, "")
	require.Equal(t, http.StatusOK, yearlyCheckout.Code, yearlyCheckout.Body.String())
	var yearlyCheckoutResp struct{ Data response.SubscriptionCheckout }
	require.NoError(t, json.Unmarshal(yearlyCheckout.Body.Bytes(), &yearlyCheckoutResp))
	yearlyOrderID := yearlyCheckoutResp.Data.OrderID

	// Pending orders can be canceled, and only canceled orders can be hidden from the user.
	require.Equal(t, http.StatusUnauthorized, send(http.MethodPost, "/api/subscription/orders/"+yearlyOrderID+"/cancel", "", "", "").Code)
	require.Equal(t, http.StatusUnauthorized, send(http.MethodDelete, "/api/subscription/orders/"+yearlyOrderID, "", "", "").Code)
	require.Equal(t, http.StatusNotFound, send(http.MethodPost, "/api/subscription/orders/missing/cancel", auth.Data.SessionID, "", "").Code)
	require.Equal(t, http.StatusNotFound, send(http.MethodDelete, "/api/subscription/orders/missing", auth.Data.SessionID, "", "").Code)
	require.Equal(t, http.StatusBadRequest, send(http.MethodDelete, "/api/subscription/orders/"+yearlyOrderID, auth.Data.SessionID, "", "").Code)

	cancelRes := send(http.MethodPost, "/api/subscription/orders/"+yearlyOrderID+"/cancel", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, cancelRes.Code, cancelRes.Body.String())
	var canceledOrder struct{ Data response.SubscriptionOrder }
	require.NoError(t, json.Unmarshal(cancelRes.Body.Bytes(), &canceledOrder))
	require.Equal(t, "canceled", canceledOrder.Data.Status)
	require.NotNil(t, canceledOrder.Data.CanceledAt)
	require.Empty(t, canceledOrder.Data.CheckoutURL)

	require.Equal(t, http.StatusBadRequest, send(http.MethodPost, "/api/subscription/orders/"+yearlyOrderID+"/cancel", auth.Data.SessionID, "", "").Code)

	deleteRes := send(http.MethodDelete, "/api/subscription/orders/"+yearlyOrderID, auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, deleteRes.Code, deleteRes.Body.String())
	require.Equal(t, http.StatusNotFound, send(http.MethodDelete, "/api/subscription/orders/"+yearlyOrderID, auth.Data.SessionID, "", "").Code)

	// Hidden orders disappear from the user's list while remaining in the database.
	afterDeleteListRes := send(http.MethodGet, "/api/subscription/orders", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, afterDeleteListRes.Code, afterDeleteListRes.Body.String())
	require.NoError(t, json.Unmarshal(afterDeleteListRes.Body.Bytes(), &orderList))
	for _, item := range orderList.Data.Orders {
		require.NotEqual(t, yearlyOrderID, item.ID)
	}

	var hiddenOrder db.SubscriptionOrder
	require.NoError(t, database.Where("request_id = ?", yearlyOrderID).Take(&hiddenOrder).Error)
	require.Equal(t, db.SubscriptionOrderStatusCanceled, hiddenOrder.Status)
	require.NotNil(t, hiddenOrder.HiddenAt)

	creemPriceCents = 1483
	require.Equal(t, http.StatusBadGateway, send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"neko_pass","period":"year"}`, "").Code)

	billingType, expectedProduct = "onetime", otherProductID
	creemPriceCents, creemCurrency = otherPlan.PriceCents, otherPlan.Currency
	otherCheckout := send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"other_plan","period":"month"}`, "")
	require.Equal(t, http.StatusOK, otherCheckout.Code, otherCheckout.Body.String())
	unknownCheckout := send(http.MethodPost, checkoutPath, auth.Data.SessionID, `{"code":"unknown","period":"month"}`, "")
	require.Equal(t, http.StatusNotFound, unknownCheckout.Code)
	require.JSONEq(t, `{"error":404,"msg":"套餐不存在"}`, unknownCheckout.Body.String())
	require.NoError(t, database.Model(&otherPlan).Update("enabled", false).Error)

	const profilePath = "/api/users/pass-owner/profile"
	profile := func() response.UserProfile {
		t.Helper()
		w := send(http.MethodGet, profilePath, "", "", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var payload struct{ Data response.UserProfile }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
		return payload.Data
	}
	paidAt := time.Now().Add(-time.Hour).Truncate(time.Millisecond).UTC()
	eventAt := paidAt.Add(30 * time.Minute)
	eventWithUnits := func(orderID, product, ref string, deliveredAt time.Time, units *int) string {
		unitsJSON := ""
		if units != nil {
			unitsJSON = fmt.Sprintf(`"units":%d,`, *units)
		}
		return fmt.Sprintf(`{"eventType":"checkout.completed","created_at":%d,"object":{"status":"completed",%s
			"order":{"id":%q,"product":%q,"status":"paid","created_at":%q},
			"product":{"id":%q,"billing_type":"onetime"},
			"metadata":{"nekobox_reference":%q}}}`, deliveredAt.UnixMilli(), unitsJSON, orderID, product, paidAt.Format(time.RFC3339Nano), product, ref)
	}
	event := func(orderID, product, ref string, deliveredAt time.Time) string {
		return eventWithUnits(orderID, product, ref, deliveredAt, nil)
	}
	intPtr := func(v int) *int { return &v }
	sign := func(body string) string {
		mac := hmac.New(sha256.New, []byte(conf.Creem.WebhookSecret))
		_, _ = mac.Write([]byte(body))
		return hex.EncodeToString(mac.Sum(nil))
	}
	reference := references[productID]
	valid := event("ord_pass", productID, reference, eventAt)
	tamperedReference := event("ord_tampered", productID, references[otherProductID], eventAt)
	require.Equal(t, http.StatusUnauthorized, send(http.MethodPost, webhookPath, "", valid, "00").Code)
	require.Equal(t, http.StatusOK, send(http.MethodPost, webhookPath, "", tamperedReference, sign(tamperedReference)).Code)
	unrelated := `{"eventType":"subscription.active","object":{"product":"prod_pass"}}`
	require.Equal(t, http.StatusOK, send(http.MethodPost, webhookPath, "", unrelated, sign(unrelated)).Code)
	for _, tt := range []struct {
		name, body string
		status     int
	}{
		{"oversized request", strings.Repeat(" ", 1<<20+1), http.StatusBadRequest},
		{"malformed envelope", `{"eventType":`, http.StatusBadRequest},
		{"malformed checkout", `{"eventType":"checkout.completed","object":[]}`, http.StatusBadRequest},
		{"malformed refund", `{"eventType":"refund.created","object":[]}`, http.StatusBadRequest},
		{"unpaid order", strings.Replace(valid, `"status":"paid"`, `"status":"pending"`, 1), http.StatusOK},
		{"missing order ID", event("", productID, reference, eventAt), http.StatusBadRequest},
		{"zero units", eventWithUnits("ord_zero_units", productID, reference, eventAt, intPtr(0)), http.StatusBadRequest},
		{"negative units", eventWithUnits("ord_neg_units", productID, reference, eventAt, intPtr(-1)), http.StatusBadRequest},
		{"excessive units", eventWithUnits("ord_huge_units", productID, reference, eventAt, intPtr(db.MaxSubscriptionGrantUnits+1)), http.StatusBadRequest},
		{"missing refund order ID", `{"eventType":"refund.created","object":{"status":"succeeded","transaction":{"amount_paid":1250,"refunded_amount":1250}}}`, http.StatusBadRequest},
		{"unmapped product", event("ord_unmapped", "prod_unmapped", creemUserReference(strconv.FormatUint(uint64(user.ID), 10), "prod_unmapped"), eventAt), http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := send(http.MethodPost, webhookPath, "", tt.body, sign(tt.body))
			require.Equal(t, tt.status, w.Code, w.Body.String())
		})
	}
	var count int64
	require.NoError(t, database.Model(&db.UserSubscription{}).Count(&count).Error)
	require.Zero(t, count)
	require.NoError(t, database.Model(&db.SubscriptionRefund{}).Count(&count).Error)
	require.Zero(t, count)
	require.Equal(t, map[string]any{}, profile().Features)

	otherOrder := event("ord_other", otherProductID, references[otherProductID], eventAt)
	require.Equal(t, http.StatusOK, send(http.MethodPost, webhookPath, "", otherOrder, sign(otherOrder)).Code)
	var otherPeriod db.UserSubscription
	require.NoError(t, database.Where("creem_order_id = ?", "ord_other").Take(&otherPeriod).Error)
	require.Equal(t, otherPlan.ID, otherPeriod.SubscriptionID)
	require.Equal(t, map[string]any{extraFeature: "basic"}, profile().Features)

	results := make(chan int, 3)
	resend := event("ord_pass", productID, reference, eventAt.Add(15*time.Minute))
	for _, body := range []string{valid, resend, event("ord_next", productID, reference, eventAt)} {
		go func() { results <- send(http.MethodPost, webhookPath, "", body, sign(body)).Code }()
	}
	for range 3 {
		require.Equal(t, http.StatusOK, <-results)
	}
	features, err := json.Marshal(profile().Features)
	require.NoError(t, err)
	require.JSONEq(t, `{"avatar_badge":true,"max_images":9,"nullable_feature":null,"extra_feature":`+extraFeatureValue+`}`, string(features))

	var periods []db.UserSubscription
	require.NoError(t, database.Where("subscription_id = ?", plan.ID).Order("starts_at").Find(&periods).Error)
	require.Len(t, periods, 2)
	require.WithinDuration(t, paidAt, periods[0].StartsAt, 0)
	require.WithinDuration(t, periods[0].EndsAt, periods[1].StartsAt, 0)

	refund := func(orderID, status string, refundedAmount int) string {
		return fmt.Sprintf(`{"eventType":"refund.created","object":{"status":%q,"refund_amount":250,
			"transaction":{"order":%q,"amount_paid":%d,"refunded_amount":%d}}}`, status, orderID, priceCents, refundedAmount)
	}
	sendWebhook := func(body string) {
		t.Helper()
		w := send(http.MethodPost, webhookPath, "", body, sign(body))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}
	activeOrder, nextOrder := periods[0].CreemOrderID, periods[1].CreemOrderID
	fullRefund := refund(activeOrder, "succeeded", priceCents)
	require.Equal(t, http.StatusUnauthorized, send(http.MethodPost, webhookPath, "", fullRefund, "00").Code)
	sendWebhook(refund(activeOrder, "pending", priceCents))
	sendWebhook(refund(activeOrder, "succeeded", 250))
	sendWebhook(refund(nextOrder, "succeeded", priceCents))
	require.Equal(t, true, profile().Features["avatar_badge"])
	sendWebhook(fullRefund)
	sendWebhook(fullRefund)
	require.Equal(t, map[string]any{extraFeature: "basic"}, profile().Features)

	sendWebhook(refund("ord_refunded_first", "succeeded", priceCents))
	sendWebhook(event("ord_refunded_first", productID, reference, eventAt))
	require.Equal(t, map[string]any{extraFeature: "basic"}, profile().Features)

	sendWebhook(eventWithUnits("ord_renewal", productID, reference, eventAt, intPtr(3)))
	var renewal db.UserSubscription
	require.NoError(t, database.Where("creem_order_id = ?", "ord_renewal").Take(&renewal).Error)
	require.WithinDuration(t, paidAt, renewal.StartsAt, 0)
	require.True(t, renewal.EndsAt.After(paidAt.AddDate(0, 2, 20)))
	require.Equal(t, true, profile().Features["avatar_badge"])

	// Sync a pending order whose Creem checkout completed (fallback fulfillment without webhook).
	checkoutResponses["ch_test_2"] = fmt.Sprintf(
		`{"id":"ch_test_2","status":"completed","request_id":%q,"units":3,"order":{"id":"ord_synced","product":%q,"status":"paid","amount":3750,"currency":"USD","created_at":%q}}`,
		multiUnitOrderID, productID, paidAt.Format(time.RFC3339Nano),
	)
	syncPaid := send(http.MethodPost, "/api/subscription/orders/"+multiUnitOrderID+"/sync", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, syncPaid.Code, syncPaid.Body.String())
	require.NoError(t, json.Unmarshal(syncPaid.Body.Bytes(), &syncedOrder))
	require.Equal(t, "paid", syncedOrder.Data.Status)
	require.NotNil(t, syncedOrder.Data.PaidAt)
	require.Empty(t, syncedOrder.Data.CheckoutURL)

	var syncedPeriod db.UserSubscription
	require.NoError(t, database.Where("creem_order_id = ?", "ord_synced").Take(&syncedPeriod).Error)
	require.Equal(t, user.ID, syncedPeriod.UserID)
	require.WithinDuration(t, renewal.EndsAt, syncedPeriod.StartsAt, 0)
	require.NotNil(t, syncedOrder.Data.StartsAt)
	require.NotNil(t, syncedOrder.Data.EndsAt)
	require.Equal(t, syncedPeriod.StartsAt.UTC().Format(time.RFC3339), *syncedOrder.Data.StartsAt)
	require.Equal(t, syncedPeriod.EndsAt.UTC().Format(time.RFC3339), *syncedOrder.Data.EndsAt)

	// Plan endpoint returns the merged active membership span for the signed-in owner only.
	getPlanAs := func(sessionID string) response.SubscriptionPlan {
		w := send(http.MethodGet, "/api/subscription/plans/neko_pass", sessionID, "", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		var body struct{ Data response.SubscriptionPlan }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return body.Data
	}
	require.Nil(t, getPlanAs("").Membership)
	activePlan := getPlanAs(auth.Data.SessionID)
	require.NotNil(t, activePlan.Membership)
	require.Equal(t, "month", activePlan.Membership.Period)
	require.Equal(t, renewal.StartsAt.UTC().Format(time.RFC3339), activePlan.Membership.StartsAt)
	require.Equal(t, syncedPeriod.EndsAt.UTC().Format(time.RFC3339), activePlan.Membership.EndsAt)

	// Re-syncing an already-paid order and listing orders both include validity windows for paid orders only.
	resyncPaid := send(http.MethodPost, "/api/subscription/orders/"+multiUnitOrderID+"/sync", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, resyncPaid.Code, resyncPaid.Body.String())
	require.NoError(t, json.Unmarshal(resyncPaid.Body.Bytes(), &syncedOrder))
	require.NotNil(t, syncedOrder.Data.StartsAt)
	require.NotNil(t, syncedOrder.Data.EndsAt)
	require.Equal(t, syncedPeriod.StartsAt.UTC().Format(time.RFC3339), *syncedOrder.Data.StartsAt)
	require.Equal(t, syncedPeriod.EndsAt.UTC().Format(time.RFC3339), *syncedOrder.Data.EndsAt)

	listedAfterPay := send(http.MethodGet, "/api/subscription/orders", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, listedAfterPay.Code, listedAfterPay.Body.String())
	require.NoError(t, json.Unmarshal(listedAfterPay.Body.Bytes(), &orderList))
	byID := make(map[string]response.SubscriptionOrder, len(orderList.Data.Orders))
	for _, item := range orderList.Data.Orders {
		byID[item.ID] = item
	}
	require.NotNil(t, byID[multiUnitOrderID].StartsAt)
	require.NotNil(t, byID[multiUnitOrderID].EndsAt)
	require.Equal(t, syncedPeriod.StartsAt.UTC().Format(time.RFC3339), *byID[multiUnitOrderID].StartsAt)
	require.Equal(t, syncedPeriod.EndsAt.UTC().Format(time.RFC3339), *byID[multiUnitOrderID].EndsAt)
	require.Nil(t, byID[firstOrderID].StartsAt)
	require.Nil(t, byID[firstOrderID].EndsAt)

	// Refunded orders omit validity windows once revoked and shrink the active membership end date.
	sendWebhook(refund("ord_synced", "succeeded", priceCents*3))
	planAfterRefund := getPlanAs(auth.Data.SessionID)
	require.NotNil(t, planAfterRefund.Membership)
	require.Equal(t, renewal.EndsAt.UTC().Format(time.RFC3339), planAfterRefund.Membership.EndsAt)
	listedAfterRefund := send(http.MethodGet, "/api/subscription/orders", auth.Data.SessionID, "", "")
	require.Equal(t, http.StatusOK, listedAfterRefund.Code, listedAfterRefund.Body.String())
	var refundedList struct{ Data response.SubscriptionOrderList }
	require.NoError(t, json.Unmarshal(listedAfterRefund.Body.Bytes(), &refundedList))
	foundRefunded := false
	for _, item := range refundedList.Data.Orders {
		if item.ID == multiUnitOrderID {
			foundRefunded = true
			require.Equal(t, "refunded", item.Status)
			require.Nil(t, item.StartsAt)
			require.Nil(t, item.EndsAt)
		}
	}
	require.True(t, foundRefunded)
}
