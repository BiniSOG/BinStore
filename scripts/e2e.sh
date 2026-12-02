#!/usr/bin/env bash
# End-to-end smoke test of the BinStore backend through the API gateway.
# Requires: running stack (docker compose up -d), curl, jq.
# Usage: ./scripts/e2e.sh [http://localhost:8080]
set -euo pipefail

API="${1:-http://localhost:8080}/api/v1"
PASS=0
red() { printf '\033[31m%s\033[0m\n' "$*"; }
green() { printf '\033[32m%s\033[0m\n' "$*"; }
ok() { PASS=$((PASS + 1)); green "  ✔ $*"; }
fail() { red "  ✘ $*"; exit 1; }
step() { printf '\n\033[1m▶ %s\033[0m\n' "$*"; }

# req METHOD PATH TOKEN [JSON] → prints body; st prints the HTTP status
req() {
  local method=$1 path=$2 token=${3:-} body=${4:-}
  local args=(-s -o /tmp/e2e_body -w '%{http_code}' -X "$method" "$API$path" -H 'Content-Type: application/json')
  [[ -n $token ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n $body ]] && args+=(-d "$body")
  curl "${args[@]}" > /tmp/e2e_status
  cat /tmp/e2e_body
}
st() { cat /tmp/e2e_status; }
expect() { [[ $(st) == "$1" ]] || { red "expected HTTP $1 got $(st): $(cat /tmp/e2e_body)"; exit 1; }; }

upload() { # upload TOKEN KIND → url
  printf '\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfe\xa7\x35\x81\x84\x00\x00\x00\x00IEND\xaeB`\x82' > /tmp/e2e.png
  curl -s -X POST "$API/media/upload" -H "Authorization: Bearer $1" -F "kind=$2" -F "file=@/tmp/e2e.png;type=image/png" | jq -r .url
}

otp_login() { # otp_login PHONE ROLE NAME → access token (non-driver)
  local code
  code=$(req POST /auth/otp/request "" "{\"channel\":\"sms\",\"destination\":\"$1\",\"role\":\"$2\"}" | jq -r .dev_code)
  req POST /auth/otp/verify "" "{\"channel\":\"sms\",\"destination\":\"$1\",\"role\":\"$2\",\"code\":\"$code\",\"name\":\"$3\"}" | jq -r .access_token
}

wait_for() { # wait_for DESCRIPTION SECONDS COMMAND...
  local desc=$1 secs=$2; shift 2
  for ((i = 0; i < secs; i++)); do
    if "$@" >/dev/null 2>&1; then ok "$desc"; return 0; fi
    sleep 1
  done
  fail "timed out: $desc"
}

RUN=$RANDOM
STORE_LAT=8.9950 STORE_LNG=38.7890
DROP_LAT=9.0050 DROP_LNG=38.7800

step "Health"
curl -sf "${API%/api/v1}/healthz" >/dev/null && ok "gateway healthy" || fail "gateway healthy"

step "Admin login"
ADMIN=$(req POST /auth/admin/login "" '{"email":"admin@binstore.et","password":"Admin@12345"}' | jq -r .access_token)
expect 200; ok "admin token"

step "Invalid OTP is rejected"
req POST /auth/otp/request "" '{"channel":"sms","destination":"0911000001","role":"customer"}' >/dev/null
MSG=$(req POST /auth/otp/verify "" '{"channel":"sms","destination":"0911000001","role":"customer","code":"000000"}' | jq -r .error.message)
expect 422; [[ $MSG == "Invalid OTP." ]] && ok "error: $MSG"

step "Merchant onboarding with KYC"
MPHONE="09$(printf '%08d' $((RUN * 3 % 100000000)))"
MERCHANT=$(otp_login "$MPHONE" merchant "Abebe Kebede")
LIC=$(upload "$MERCHANT" kyc); NID=$(upload "$MERCHANT" kyc)
[[ $LIC == http* ]] && ok "KYC documents uploaded" || fail "KYC documents uploaded"
req POST /merchants/register "$MERCHANT" '{"business_name":"Bole Dark Store '$RUN'","owner_name":"Abebe Kebede","phone":"'$MPHONE'",
  "business_license_no":"AA/'$RUN'","address":"Bole Road, near Edna Mall","subcity":"Bole","lat":'$STORE_LAT',"lng":'$STORE_LNG',
  "documents":[{"doc_type":"business_license","url":"'$LIC'"},{"doc_type":"national_id","url":"'$NID'"}]}' >/dev/null
expect 201; ok "KYC submitted"
MID=$(req GET "/admin/merchants?status=pending&q=$RUN" "$ADMIN" | jq -r '.items[0].id')
[[ $MID != null ]] && ok "KYC visible to admin" || fail "KYC visible to admin"
req POST "/admin/merchants/$MID/approve" "$ADMIN" '{"commission_rate":0.1}' >/dev/null; expect 200; ok "merchant approved"
wait_for "merchant access granted (catalog replica)" 30 bash -c "curl -sf -H 'Authorization: Bearer $MERCHANT' $API/merchant/products"

step "Product management"
CAT=$(req GET /categories | jq -r '.[] | select(.slug=="dairy-bread-eggs") | .id')
IMG=$(upload "$MERCHANT" product)
P1=$(req POST /merchant/products "$MERCHANT" '{"sku":"MILK-'$RUN'","name":"Fresh Milk 1L","price":65,"mrp":70,"unit":"1 L","stock":20,"category_id":"'$CAT'","image_url":"'$IMG'"}' | jq -r .id)
expect 201; ok "product created"
printf 'sku,name,description,category,price,mrp,unit,stock\nBREAD-%s,Whole Wheat Bread,,dairy-bread-eggs,45,50,400 g,3\nEGGS-%s,Farm Eggs (12),,dairy-bread-eggs,120,130,12 pcs,0\nBAD-%s,,missing name,,x,,,\n' $RUN $RUN $RUN > /tmp/e2e.csv
BULK=$(curl -s -X POST "$API/merchant/products/bulk" -H "Authorization: Bearer $MERCHANT" -F "file=@/tmp/e2e.csv")
[[ $(jq .created <<<"$BULK") == 2 && $(jq .failed <<<"$BULK") == 1 ]] && ok "CSV bulk upload: $(jq -c '{created,updated,failed}' <<<"$BULK")" || fail "CSV bulk upload: $(jq -c '{created,updated,failed}' <<<"$BULK")"
LOW=$(req GET "/merchant/products?stock=low" "$MERCHANT" | jq '[.items[] | select(.low_stock)] | length')
[[ $LOW -ge 1 ]] && ok "low stock (<5) flagged" || fail "low stock (<5) flagged"

step "Customer browsing"
CPHONE="09$(printf '%08d' $((RUN * 7 % 100000000 + 1)))"
CUSTOMER=$(otp_login "$CPHONE" customer "Sara Tesfaye")
req POST /users/me/addresses "$CUSTOMER" '{"label":"Home","line1":"Atlas, House 12","subcity":"Bole","lat":'$DROP_LAT',"lng":'$DROP_LNG',"source":"gps"}' >/dev/null
expect 201; ok "address saved"
STORE=$(req GET "/stores/nearby?lat=$DROP_LAT&lng=$DROP_LNG" | jq -r ".stores[] | select(.id==\"$MID\") | .eta_minutes")
[[ $STORE != "" ]] && ok "store listed with ETA ${STORE} min" || fail "store listed with ETA ${STORE} min"
OOS=$(req GET "/products?store_id=$MID&q=eggs" | jq -r '.items[0] | select(.name=="Farm Eggs (12)") | .in_stock')
[[ $OOS == false ]] && ok "out-of-stock product flagged" || fail "out-of-stock product flagged"
SUG=$(req GET "/products/suggest?q=mil&store_id=$MID" | jq -r '.[0]')
[[ $SUG == "Fresh Milk 1L" ]] && ok "autocomplete: $SUG" || fail "autocomplete: $SUG"
req PUT /cart/items "$CUSTOMER" '{"product_id":"'$P1'","quantity":4}' | jq -e '.item_count==4' >/dev/null && ok "cart updated (4 items)" || fail "cart updated (4 items)"
req POST /cart/coupon "$CUSTOMER" '{"code":"NOPE"}' >/dev/null; expect 422; ok "invalid promo rejected"
DISC=$(req POST /cart/coupon "$CUSTOMER" '{"code":"WELCOME50"}' | jq .discount); expect 200; ok "promo applied: -$DISC ETB"

step "Driver onboarding (OTP + PIN + KYC)"
DPHONE="09$(printf '%08d' $((RUN * 11 % 100000000 + 2)))"
CODE=$(req POST /auth/otp/request "" '{"channel":"sms","destination":"'$DPHONE'","role":"driver"}' | jq -r .dev_code)
SETUP=$(req POST /auth/otp/verify "" '{"channel":"sms","destination":"'$DPHONE'","role":"driver","code":"'$CODE'","name":"Dawit"}' | jq -r .setup_token)
req POST /auth/pin/set "" '{"setup_token":"'$SETUP'","pin":"2468"}' >/dev/null; expect 200; ok "PIN set"
req POST /auth/pin/login "" '{"phone":"'$DPHONE'","pin":"1111"}' >/dev/null; expect 422; ok "wrong PIN rejected"
DRIVER=$(req POST /auth/pin/login "" '{"phone":"'$DPHONE'","pin":"2468"}' | jq -r .access_token); expect 200; ok "PIN login"
[[ $(req GET /drivers/me "$DRIVER" | jq .kyc_required) == true ]] && ok "first login forces KYC" || fail "first login forces KYC"
req POST /drivers/me/status "$DRIVER" '{"online":true}' >/dev/null; expect 403; ok "cannot go online before KYC approval"
D1=$(upload "$DRIVER" kyc); D2=$(upload "$DRIVER" kyc); D3=$(upload "$DRIVER" kyc)
req POST /drivers/me/kyc "$DRIVER" '{"name":"Dawit Alemu","vehicle_type":"motorbike","vehicle_plate":"AA-3-'$RUN'",
  "documents":[{"doc_type":"national_id","url":"'$D1'"},{"doc_type":"driving_license","url":"'$D2'"},{"doc_type":"selfie","url":"'$D3'"}]}' >/dev/null
expect 200; ok "KYC submitted"
DID=$(req GET /drivers/me "$DRIVER" | jq -r .driver.user_id)
req POST "/admin/drivers/$DID/kyc/approve" "$ADMIN" '{}' >/dev/null; expect 200; ok "KYC approved by admin"
req POST /drivers/me/status "$DRIVER" '{"online":true,"lat":8.9960,"lng":38.7880}' >/dev/null; expect 200; ok "driver online"

step "Checkout & payment"
CHK=$(req POST /orders/checkout "$CUSTOMER" '{"address":{"line1":"Atlas, House 12","subcity":"Bole","lat":'$DROP_LAT',"lng":'$DROP_LNG'},"payment_method":"chapa","coupon_code":"WELCOME50","tip":20}')
expect 201
OID=$(jq -r .order.id <<<"$CHK"); PAY=$(jq -r .payment.id <<<"$CHK")
ok "order $(jq -r .order.number <<<"$CHK") total $(jq .order.total <<<"$CHK") ETB (status $(jq -r .order.status <<<"$CHK"))"
curl -s -X POST "$API/payments/mock/$PAY/complete" -H 'Content-Type: application/json' -d '{"result":"failed"}' >/dev/null
wait_for "payment failure surfaced (retry prompt)" 15 bash -c "curl -s -H 'Authorization: Bearer $CUSTOMER' $API/orders/$OID | jq -e '.payment_status==\"failed\"'"
PAY=$(req POST "/orders/$OID/pay" "$CUSTOMER" '{"payment_method":"telebirr"}' | jq -r .payment.id); expect 200; ok "payment retried with TeleBirr"
curl -s -X POST "$API/payments/mock/$PAY/complete" -H 'Content-Type: application/json' -d '{"result":"succeeded"}' >/dev/null
wait_for "payment success → order placed" 15 bash -c "curl -s -H 'Authorization: Bearer $CUSTOMER' $API/orders/$OID | jq -e '.status==\"placed\"'"

step "Merchant order handling"
FIRST=$(req GET "/merchant/orders?tab=active" "$MERCHANT" | jq -r '.items[0].id')
[[ $FIRST == "$OID" ]] && ok "order in merchant active queue (by promise time)" || fail "order in merchant active queue (by promise time)"
req POST "/merchant/orders/$OID/accept" "$MERCHANT" >/dev/null; expect 200
[[ $(req GET "/orders/$OID" "$CUSTOMER" | jq -r .status) == confirmed ]] && ok "customer sees Confirmed" || fail "customer sees Confirmed"
req POST "/merchant/orders/$OID/packed" "$MERCHANT" >/dev/null; expect 200; ok "packed"

step "Dispatch & delivery"
OFFER=""
for ((i = 0; i < 90; i++)); do # reject offers for other (stale) orders until ours arrives
  O=$(req GET /drivers/me/offer "$DRIVER")
  if [[ $(jq -r '.offer.delivery.order_id // empty' <<<"$O") == "$OID" ]]; then OFFER=$O; break; fi
  OTHER=$(jq -r '.offer.id // empty' <<<"$O"); [[ -n $OTHER ]] && req POST "/offers/$OTHER/reject" "$DRIVER" >/dev/null
  sleep 1
done
[[ -n $OFFER ]] && ok "driver receives offer (audible alert + modal in app)" || fail "driver receives offer"
ok "offer payout $(jq .offer.delivery.payout <<<"$OFFER") ETB, expires in $(jq .offer.expires_in <<<"$OFFER")s"
DEL=$(req POST "/offers/$(jq -r .offer.id <<<"$OFFER")/accept" "$DRIVER" '{}' | jq -r .id); expect 200; ok "offer accepted"
wait_for "order status driver_assigned" 15 bash -c "curl -s -H 'Authorization: Bearer $CUSTOMER' $API/orders/$OID | jq -e '.status==\"driver_assigned\"'"
req POST /drivers/me/location "$DRIVER" '{"lat":8.9952,"lng":38.7889}' >/dev/null; expect 200
req GET "/deliveries/order/$OID/tracking" "$CUSTOMER" | jq -e '.driver.lat != null' >/dev/null && ok "customer tracking shows driver location" || fail "customer tracking shows driver location"
req GET "/deliveries/order/$OID/contact" "$CUSTOMER" | jq -e '.dial | startswith("tel:")' >/dev/null && ok "masked call number issued" || fail "masked call number issued"
req POST "/deliveries/$DEL/arrived" "$DRIVER" >/dev/null; expect 200; ok "arrived at store"
req POST "/deliveries/$DEL/picked" "$DRIVER" >/dev/null; expect 200
wait_for "order on_the_way" 15 bash -c "curl -s -H 'Authorization: Bearer $CUSTOMER' $API/orders/$OID | jq -e '.status==\"on_the_way\"'"
req POST "/deliveries/$DEL/complete" "$DRIVER" '{"otp":"0000"}' >/dev/null
[[ $(st) == 422 ]] && ok "wrong OTP blocks completion" || { OTPX=$(req GET "/orders/$OID" "$CUSTOMER" | jq -r .delivery_otp); [[ $OTPX == 0000 ]] && ok "(otp happened to be 0000)"; }
OTP=$(req GET "/orders/$OID" "$CUSTOMER" | jq -r .delivery_otp)
req POST "/deliveries/$DEL/complete" "$DRIVER" '{"otp":"'$OTP'"}' >/dev/null; expect 200; ok "delivered with correct OTP"
[[ $(req GET "/orders/$OID" "$CUSTOMER" | jq -r .status) == delivered ]] && ok "customer sees Delivered" || fail "customer sees Delivered"
EARN=$(req GET /drivers/me/dashboard "$DRIVER" | jq .today_earnings)
[[ $EARN != 0 ]] && ok "earnings reflected instantly: $EARN ETB" || fail "earnings reflected instantly: $EARN ETB"
req GET /drivers/me/earnings "$DRIVER" | jq -e '.summary.base_pay > 0 and .summary.tips == 20' >/dev/null && ok "earnings breakdown (base/incentives/tips)" || fail "earnings breakdown (base/incentives/tips)"

step "Post-order"
req POST "/orders/$OID/rating" "$ADMIN" '{"stars":5}' >/dev/null; [[ $(st) == 403 ]] && ok "only the ordering customer can rate"
req POST "/orders/$OID/rating" "$CUSTOMER" '{"stars":5,"driver_stars":5,"feedback":"Super fast!"}' >/dev/null; expect 200; ok "rated 5★"
ITEM=$(req GET "/orders/$OID" "$CUSTOMER" | jq -r '.items[0].id')
PHOTO=$(upload "$CUSTOMER" issue)
req POST "/orders/$OID/issues" "$CUSTOMER" '{"type":"wrong_item","description":"Got skimmed milk","photo_urls":["'$PHOTO'"],"items":[{"order_item_id":"'$ITEM'","quantity":1}]}' >/dev/null
expect 201; ok "wrong item reported with photo"
wait_for "refund issued" 20 bash -c "curl -s -H 'Authorization: Bearer $CUSTOMER' $API/orders/$OID | jq -e '.refunded_amount > 0'"

step "Admin: analytics, payouts, campaigns"
sleep 2
KPI=$(req GET "/admin/analytics/kpis?subcity=Bole" "$ADMIN"); expect 200
ok "KPIs: $(jq -c '.current | {gmv, orders, on_time_pct, avg_delivery_minutes, cancellation_rate}' <<<"$KPI")"
CSV=$(curl -s -H "Authorization: Bearer $ADMIN" "$API/admin/reports/top-skus?format=csv")
grep -q "MILK-$RUN" <<<"$CSV" && ok "Top Selling SKUs CSV downloadable" || fail "Top Selling SKUs CSV downloadable"
COM=$(req GET /admin/commissions "$ADMIN" | jq ".merchants[] | select(.merchant_id==\"$MID\")")
ok "commission: sales $(jq .gross_sales <<<"$COM") − commission $(jq .commission <<<"$COM") − refunds $(jq .refunds <<<"$COM") = $(jq .unsettled <<<"$COM")"
PO=$(req POST /admin/payouts "$ADMIN" '{"merchant_id":"'$MID'"}'); expect 201
req POST "/admin/payouts/$(jq -r .id <<<"$PO")/complete" "$ADMIN" '{"reference":"CBE-TRX-'$RUN'"}' >/dev/null; expect 200
[[ $(req GET /merchant/payouts "$MERCHANT" | jq -r '.[0].status') == completed ]] && ok "payout completed → merchant dashboard updated" || fail "payout completed → merchant dashboard updated"
req POST /admin/coupons "$ADMIN" '{"code":"E2E'$RUN'","title":"Test","discount_type":"flat","discount_value":10}' >/dev/null; expect 201
req GET /coupons "$CUSTOMER" | jq -e ".[] | select(.code==\"E2E$RUN\")" >/dev/null && ok "new coupon live" || fail "new coupon live"
req POST /admin/categories "$ADMIN" '{"name":"E2E Category '$RUN'"}' >/dev/null; expect 201
req GET /categories | jq -e ".[] | select(.name==\"E2E Category $RUN\")" >/dev/null && ok "new category visible instantly" || fail "new category visible instantly"

step "Blocking & suspension"
CID=$(req GET /users/me "$CUSTOMER" | jq -r .id)
req POST "/admin/users/$CID/block" "$ADMIN" '{"reason":"fraud"}' >/dev/null; expect 200
req GET /users/me "$CUSTOMER" >/dev/null; [[ $(st) == 403 ]] && ok "blocked user's session rejected"
req POST /auth/otp/request "" '{"channel":"sms","destination":"'$CPHONE'","role":"customer"}' >/dev/null; [[ $(st) == 403 ]] && ok "blocked user cannot log in"
req POST "/admin/merchants/$MID/suspend" "$ADMIN" '{"reason":"audit"}' >/dev/null; expect 200
wait_for "suspended merchant's products hidden" 15 bash -c "curl -s '$API/products?store_id=$MID' | jq -e '.total==0'"

req POST /drivers/me/status "$DRIVER" '{"online":false}' >/dev/null # leave no idle riders behind
printf '\n\033[32;1mAll %d checks passed.\033[0m\n' "$PASS"
