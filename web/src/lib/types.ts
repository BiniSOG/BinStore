export interface OrderItem {
  id: string;
  product_id: string;
  sku: string;
  name: string;
  unit: string;
  image_url: string;
  unit_price: number;
  quantity: number;
  line_total: number;
}

export interface Order {
  id: string;
  number: string;
  customer_id: string;
  customer_name: string;
  customer_phone?: string;
  store_id: string;
  store_name: string;
  status: string;
  subtotal: number;
  discount: number;
  delivery_fee: number;
  tip: number;
  total: number;
  refunded_amount: number;
  coupon_code: string;
  payment_method: string;
  payment_status: string;
  drop_address: { line1?: string; line2?: string; subcity?: string; label?: string };
  subcity: string;
  notes: string;
  eta_minutes: number;
  promise_at: string | null;
  driver_id: string | null;
  driver_name: string;
  driver_vehicle: string;
  is_delayed: boolean;
  reason: string;
  placed_at: string | null;
  delivered_at: string | null;
  created_at: string;
  item_count: number;
  items: OrderItem[];
  timeline?: { status: string; note: string; actor: string; created_at: string }[];
  rating?: { stars: number; driver_stars: number | null; feedback: string } | null;
}

export interface Merchant {
  id: string;
  owner_user_id: string;
  business_name: string;
  owner_name: string;
  phone: string;
  email: string;
  business_license_no: string;
  tin: string;
  address: string;
  subcity: string;
  lat: number;
  lng: number;
  prep_minutes: number;
  commission_rate: number;
  is_open: boolean;
  status: "pending" | "approved" | "rejected" | "suspended";
  status_reason: string;
  approved_at: string | null;
  created_at: string;
  documents: { id: string; doc_type: string; url: string }[];
}

export interface Product {
  id: string;
  store_id: string;
  category_id: string | null;
  category_name: string;
  sku: string;
  name: string;
  description: string;
  price: number;
  mrp: number;
  unit: string;
  image_url: string;
  stock: number;
  low_stock_threshold: number;
  shelf_location: string;
  is_active: boolean;
  in_stock: boolean;
  low_stock: boolean;
}

export interface Category {
  id: string;
  name: string;
  slug: string;
  icon_url: string;
  color: string;
  sort_order: number;
  is_active: boolean;
}

export interface Driver {
  user_id: string;
  name: string;
  phone: string;
  vehicle_type: string;
  vehicle_plate: string;
  kyc_status: string;
  kyc_reason: string;
  is_online: boolean;
  is_blocked: boolean;
  blocked_until: string | null;
  last_seen_at: string | null;
  created_at: string;
  busy: boolean;
  distance_km?: number;
  documents?: { id: string; doc_type: string; url: string }[];
}

export interface Delivery {
  id: string;
  order_id: string;
  order_number: string;
  store_name: string;
  store_address: string;
  drop_address: string;
  subcity: string;
  distance_km: number;
  payout: number;
  status: string;
  driver_id: string | null;
  driver_name: string;
  attempts: number;
  needs_admin: boolean;
  created_at: string;
}

export interface Coupon {
  id: string;
  code: string;
  title: string;
  description: string;
  discount_type: "percent" | "flat" | "free_delivery";
  discount_value: number;
  max_discount: number;
  min_order: number;
  starts_at: string;
  ends_at: string | null;
  usage_limit: number;
  per_user_limit: number;
  used_count: number;
  first_order_only: boolean;
  is_public: boolean;
  is_active: boolean;
}
