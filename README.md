# BinStore

Quick-commerce platform: groceries and essentials delivered in 15–30 minutes from dark stores.

| Client | Tech | Who |
|---|---|---|
| **Customer app** | Flutter (Android / iOS) | Shoppers: browse, order, pay, track |
| **Store Manager app** | Flutter (Android / iOS) | Dark-store staff: orders, stock, reports |
| **Delivery Partner app** | Flutter (Android / iOS) | Riders: offers, navigation, OTP drop-off, earnings |
| **Web console** | Next.js | Admin dashboard and merchant portal (web/tablet) |
| **Backend** | Go microservices, PostgreSQL, NATS JetStream, Redis, S3 | Everything above |

## Architecture

```mermaid
flowchart LR
  subgraph Clients
    C[Customer app]:::m
    M[Store Manager app]:::m
    D[Delivery Partner app]:::m
    W[Next.js console<br/>admin + merchant]:::w
  end
  C & M & D & W -->|HTTPS + WebSocket| G[API Gateway<br/>routing · CORS · rate limit · blocked users]
  G --> AUTH[auth] & MER[merchant] & CAT[catalog] & ORD[order] & PAY[payment] & DEL[delivery] & NOT[notification] & ANA[analytics] & MED[media]
  ORD -- sync HTTP --> CAT & PAY & AUTH
  DEL -- sync HTTP --> ORD
  AUTH & MER & CAT & ORD & PAY & DEL & NOT & ANA -. events .- N[(NATS JetStream)]
  AUTH & MER & CAT & ORD & PAY & DEL & NOT & ANA --> PG[(PostgreSQL<br/>one DB per service)]
  AUTH & CAT & PAY & DEL & G --> R[(Redis)]
  MED --> S3[(S3 storage)]
  PAY --> PSP[TeleBirr · Chapa · ArifPay]
  classDef m fill:#e6f4ec,stroke:#0b7a3e
  classDef w fill:#fff6dc,stroke:#d99a00
```

- **Database per service.** Each service owns its PostgreSQL database and migrations (embedded and applied at startup).
- **Event-driven replication.** Services publish domain events to a NATS JetStream stream (`binstore.*`) and consume them with durable consumers. Examples: `merchant.updated` replicates store data into catalog, order and payment; `order.status_changed` drives dispatch, the merchant ledger and analytics.
- **Realtime.** Core NATS subjects (`rt.user.<id>`) fan out to every notification-service replica, which pushes them over WebSocket. That covers order status, the rider's live location and new-order and new-offer alerts. Firebase push is optional.
- **Synchronous calls** are used only where an immediate answer is needed: stock reservation at checkout, payment intents and delivery-OTP verification. They're authenticated with an internal token, and the gateway never exposes `/internal/*`.

### Services

| Service | Responsibility |
|---|---|
| `gateway` | Single entry point `/api/v1/*`, longest-prefix routing, CORS, Redis rate limiting (stricter on OTP/PIN), rejects tokens of blocked users, WebSocket proxy |
| `auth` | Phone/email OTP (Redis, 5 min TTL, 30 s resend, 5 attempts), driver PIN (bcrypt, lockout), admin login, JWT + rotating refresh tokens, profiles, saved addresses (GPS or manual), user blocking |
| `merchant` | Store registration with KYC (license, ID, phone mandatory), admin approve/reject/suspend/reinstate, commission rate, open/close, prep time |
| `catalog` | Categories (cached in Redis, invalidated on change), nearby stores sorted by ETA, products, trigram search + autocomplete, price/stock/fast-delivery filters, CSV bulk upsert, atomic stock reservation, low-stock alerts |
| `order` | Server-side cart (single store), coupons (percent, flat, free delivery, first-order, limits), checkout, order state machine, delayed-order flagging, unpaid-order expiry, ratings (owner + delivered only), issue reports with automatic refunds, merchant queue by promise time, sales reports |
| `payment` | Payment intents for TeleBirr / Chapa / ArifPay (sandbox mode included), webhooks verified against the gateway, reconciliation job, idempotent refunds, tokenized payment methods (OTP-authenticated, last-4 only), merchant ledger, commissions, payouts |
| `delivery` | Rider KYC, online status, location every 15 s, dispatch to the nearest free rider with **25 s offers** and automatic reallocation, admin assignment and escalation, arrived/picked/OTP completion, cancellations (**3 per week = 2-day block**), live tracking and ETA, masked calling, instant earnings (base + per km + peak incentive + tip), weekly statements |
| `notification` | Persisted in-app notifications, WebSocket hub, FCM HTTP v1 push (optional), device tokens |
| `analytics` | Order read model, KPIs (GMV, orders, on-time %, avg. delivery, cancellation rate) by sub city / store / date, top-selling SKUs and order CSV exports |
| `media` | Validated uploads (sniffed MIME type, 10 MB limit) to S3-compatible storage; KYC and issue photos are visible only to the owner and admins |

### Order lifecycle

```
pending_payment ──pay──▶ placed ──merchant accepts──▶ confirmed ──packed──▶ packed
     │                    │ merchant rejects → rejected (+ refund)            │ dispatch: 25 s offer → reallocate
     └─ 15 min → cancelled └─ customer cancels → cancelled (+ refund)           ▼
                                   delivered ◀──OTP / "received"── on_the_way ◀──picked── driver_assigned
```

## Quick start

Requirements: Docker with Compose v2.

```bash
cp .env.example .env        # optional; every value has a dev default
make up                     # docker compose up -d --build
make e2e                    # 59-check end-to-end test of the PRD flows
```

| URL | |
|---|---|
| http://localhost:8080 | API gateway (`/api/v1/...`, WebSocket `/api/v1/ws?token=`) |
| http://localhost:3000 | Web console. Admin: `admin@binstore.et` / `Admin@12345`. Merchants sign in with phone OTP |
| http://localhost:8025 | Mailpit (email OTPs in development) |
| http://localhost:8222 | NATS monitoring |
| `docker compose --profile monitoring up -d prometheus` → http://localhost:9090 | Prometheus (every service exposes `/metrics`) |

**Development conveniences** (only when `APP_ENV=development`): OTP responses include `dev_code`, and the apps show it under the code field. `PAYMENT_MODE=mock` sends checkouts to a sandbox page with "Pay now" and "Simulate failure" buttons.

## Mobile apps

```
mobile/
  packages/binstore_core/   shared: API client + token refresh, session (secure storage), realtime WebSocket,
                            models, theme, OTP sign-in, widgets
  apps/customer/            Customer
  apps/merchant/            Store Manager
  apps/driver/              Delivery Partner
```

```bash
cd mobile/apps/customer
flutter pub get
# Android emulator reaches the host at 10.0.2.2 (the default); use your LAN IP for a real phone.
flutter run --dart-define=API_URL=http://10.0.2.2:8080
```

- **Google Maps** (customer tracking and address pin, driver navigation): put `MAPS_API_KEY=...` in `android/local.properties` (or the environment). For iOS, add a `MAPS_API_KEY` build setting; `Info.plist` reads it as `GMSApiKey`.
- Cleartext HTTP is enabled for debug builds only. Release builds expect an HTTPS gateway.
- Driver onboarding: phone → OTP → set PIN → forced KYC → admin approval → go online. Daily login uses phone + PIN.

## Web console

`web/` is a Next.js App Router + Tailwind app. `NEXT_PUBLIC_API_URL` is baked in at build time (a compose build arg).

- **Admin:** overview KPIs with sub-city/date filters, orders (delayed > 30 min flagged, cancel + refund, assign/reassign driver), dispatch queue, merchant KYC review, driver KYC and unblock, customers (block/unblock), categories, coupons, commissions and payouts, support issues, reports with CSV download, analytics.
- **Merchant portal:** KYC registration and status, live order queue with sound alerts (accept/reject/pack), products and stock (low stock highlighted, CSV template and bulk upload), daily/weekly reports, earnings and payouts, store settings.

## PRD coverage

| PRD | Implementation |
|---|---|
| 2.1.1 OTP login (phone/email), invalid OTP → "Invalid OTP." | `auth`: `/auth/otp/request`, `/auth/otp/verify`; exact error string |
| GPS auto-detect / manual address | Customer app address screen (GPS with accuracy shown; map pin + manual entry when GPS is off); `source` saved |
| 2.1.2 Stores sorted by fastest ETA, out-of-stock badge, search < 2 s with autocomplete, filters, instant cart badge | `catalog`: `/stores/nearby`, trigram-indexed `/products`, `/products/suggest`; app filter chips (price, in stock, ≤ 15 min) and floating cart bar |
| 2.1.3 Coupons (valid/invalid), TeleBirr / Chapa / ArifPay, success → confirmation, failure → retry | `order`: `/cart/coupon`, `/orders/checkout`, `/orders/{id}/pay`; `payment` adapters + webhooks; app payment screen |
| 2.1.4 Status flow, tracking auto-opens, driver location every 15 s, ETA, masked call | Order state machine; WebSocket `driver.location` + 15 s polling; `/deliveries/order/{id}/tracking`; `/contact` returns a proxy number + PIN (`tel:` dialer) |
| 2.1.5 History, rating (only the ordering customer, delivered), wrong item + photo → refund, tokenized cards | `/orders/{id}/rating`, `/orders/{id}/issues` (automatic refund via `refund.requested`), `/payment-methods` with OTP verification |
| 2.2.1 OTP + PIN onboarding, PIN login, forced KYC, dashboard | `/auth/pin/*`, `/drivers/me` (`kyc_required`), `/drivers/me/dashboard` |
| 2.2.2 Audible alert + modal, 25 s accept/reject, reallocation, cancellation list, 3 per week → 2-day block | Dispatcher + offer expiry job; app offer sheet with looping sound and countdown; `/drivers/me/cancellations` |
| 2.2.3 Navigation, Arrived → merchant notified, Picked, OTP or receiver confirms, wrong OTP → push to receiver | Google Maps intent; `/deliveries/{id}/arrived|picked|complete`; `/orders/{id}/received`; `delivery.otp_failed` notification |
| 2.2.4 Instant earnings, base/incentive/tip breakdown, Monday statements | `earnings` row on completion; `/drivers/me/earnings`; hourly job generates last week's statement |
| 2.3.1 KYC registration, admin approval → access within 1 min | `merchant` + `merchant.updated` event (seconds) |
| 2.3.2 Products, CSV bulk, stock 0 → out of stock | Merchant CRUD, `/merchant/products/bulk` (upsert by SKU, per-row errors) |
| 2.3.3 Accept → "Confirmed", reject → refund + notification, promise-time ordering | `/merchant/orders?tab=active` ordered by `promise_at` |
| 2.3.4 Reports, stock 0 visible to customers within 60 s, low stock < 5 yellow | Reports from order data; products aren't cached (instant); yellow rows in portal and app |
| 2.4.1 Approve/ban merchants, block customers (can't log in), suspended → products hidden | Gateway blocklist + refresh-token revocation; catalog hides non-approved stores |
| 2.4.2 Categories visible instantly, coupons live within 5 min | Category cache invalidated on write; coupons read live |
| 2.4.3 All orders, assign/reassign drivers, > 30 min flagged | `/admin/orders`, `/admin/deliveries/{id}/assign`, delay job |
| 2.4.4 Sales − commission = payout, payout complete → merchant sees it | Ledger (`sale`, `commission`, `refund`) → `/admin/payouts` → `/merchant/payouts` |
| 2.4.5 KPIs by sub city/date, Top SKUs CSV | `analytics` service |

## Non-functional notes

- **Scalability:** services are stateless and can be scaled horizontally. JetStream durable consumers share load across replicas, realtime fan-out reaches every notification replica, rate limits live in Redis, and Postgres pools are sized per service.
- **Security:** JWT (HS256, 1 h) plus rotating refresh tokens; bcrypt for PINs and passwords; OTPs stored as hashes; internal endpoints use a shared token; KYC files are private. **PCI-DSS:** card numbers are never stored, only a gateway token and the last 4 digits. Use the gateways' hosted checkout and tokenization in production. Terminate TLS at your load balancer and enable disk encryption on Postgres and storage.
- **Availability:** every container has health checks and `restart: unless-stopped`; services shut down gracefully and retry their dependencies at startup.

## Testing

```bash
make backend-test     # go vet + unit tests
make e2e              # full flow through the gateway (needs `make up`)
make web-build        # typecheck + production build
make mobile-analyze   # flutter analyze (core + 3 apps)
make mobile-test      # unit + widget smoke tests
```

## Production checklist / known gaps

- **Payment gateways:** the Chapa integration follows its public API. The TeleBirr (fabric H5) and ArifPay adapters implement the documented flows, but field names and signing must be confirmed against your merchant onboarding docs and sandbox before going live. `PAYMENT_MODE=mock` is the default.
- **Masked calling** issues a proxy number + PIN and exposes `/internal/call-masking/{pin}` for your telephony/IVR provider. The telephony integration itself isn't included.
- **Push notifications:** the backend sends FCM messages when `FCM_CREDENTIALS_JSON` is set. The apps currently use the realtime WebSocket while open; adding `firebase_messaging` (with `google-services.json` / `GoogleService-Info.plist`) and posting the token to `/devices` enables background push.
- **Driver location** is reported while the app is in the foreground. Background tracking needs a foreground service (Android) or background modes (iOS).
- **Flutter 3.50** deprecates `package:flutter/material.dart` in favour of `package:material_ui`. The apps keep the SDK import for now because go_router and other packages still build on it, so `flutter analyze` reports these as info.
- Kubernetes manifests are not included; the Compose file documents every service, its environment and its dependencies.
