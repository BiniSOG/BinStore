// Data models shared by the BinStore apps (mirrors the gateway's JSON).

double _d(Object? v) => v == null ? 0 : (v as num).toDouble();
int _i(Object? v) => v == null ? 0 : (v as num).toInt();
String _s(Object? v) => v == null ? '' : '$v';
DateTime? _t(Object? v) => v == null ? null : DateTime.tryParse('$v')?.toLocal();
List<T> _list<T>(Object? v, T Function(Map<String, dynamic>) f) =>
    (v as List? ?? const []).map((e) => f(Map<String, dynamic>.from(e as Map))).toList();

class AppUser {
  AppUser({required this.id, required this.role, required this.phone, required this.email, required this.name, required this.status});

  final String id, role, phone, email, name, status;

  factory AppUser.fromJson(Map<String, dynamic> j) =>
      AppUser(id: _s(j['id']), role: _s(j['role']), phone: _s(j['phone']), email: _s(j['email']), name: _s(j['name']), status: _s(j['status']));

  Map<String, dynamic> toJson() => {'id': id, 'role': role, 'phone': phone, 'email': email, 'name': name, 'status': status};
}

class Address {
  Address({
    this.id = '',
    this.label = 'Home',
    required this.line1,
    this.line2 = '',
    this.subcity = '',
    this.city = 'Addis Ababa',
    required this.lat,
    required this.lng,
    this.source = 'manual',
    this.isDefault = false,
  });

  final String id, label, line1, line2, subcity, city, source;
  final double lat, lng;
  final bool isDefault;

  factory Address.fromJson(Map<String, dynamic> j) => Address(
        id: _s(j['id']),
        label: _s(j['label']),
        line1: _s(j['line1']),
        line2: _s(j['line2']),
        subcity: _s(j['subcity']),
        city: _s(j['city']),
        lat: _d(j['lat']),
        lng: _d(j['lng']),
        source: _s(j['source']),
        isDefault: j['is_default'] == true,
      );

  Map<String, dynamic> toJson() => {
        'label': label,
        'line1': line1,
        'line2': line2,
        'subcity': subcity,
        'city': city,
        'lat': lat,
        'lng': lng,
        'source': source,
        'is_default': isDefault,
      };

  String get short => [line1, if (subcity.isNotEmpty) subcity].join(', ');
}

class Category {
  Category({required this.id, required this.name, required this.slug, required this.iconUrl, required this.color});

  final String id, name, slug, iconUrl, color;

  factory Category.fromJson(Map<String, dynamic> j) =>
      Category(id: _s(j['id']), name: _s(j['name']), slug: _s(j['slug']), iconUrl: _s(j['icon_url']), color: _s(j['color']));
}

class Store {
  Store({required this.id, required this.name, required this.address, required this.subcity, required this.lat, required this.lng, required this.distanceKm, required this.etaMinutes});

  final String id, name, address, subcity;
  final double lat, lng, distanceKm;
  final int etaMinutes;

  factory Store.fromJson(Map<String, dynamic> j) => Store(
        id: _s(j['id']),
        name: _s(j['name']),
        address: _s(j['address']),
        subcity: _s(j['subcity']),
        lat: _d(j['lat']),
        lng: _d(j['lng']),
        distanceKm: _d(j['distance_km']),
        etaMinutes: _i(j['eta_minutes']),
      );
}

class Product {
  Product({
    required this.id,
    required this.storeId,
    required this.categoryId,
    required this.categoryName,
    required this.sku,
    required this.name,
    required this.description,
    required this.price,
    required this.mrp,
    required this.unit,
    required this.imageUrl,
    required this.stock,
    required this.lowStockThreshold,
    required this.shelfLocation,
    required this.isActive,
  });

  final String id, storeId, categoryName, sku, name, description, unit, imageUrl, shelfLocation;
  final String? categoryId;
  final double price, mrp;
  final int stock, lowStockThreshold;
  final bool isActive;

  bool get inStock => stock > 0;
  bool get lowStock => stock > 0 && stock < lowStockThreshold;
  int get discountPct => mrp > price ? ((mrp - price) / mrp * 100).round() : 0;

  factory Product.fromJson(Map<String, dynamic> j) => Product(
        id: _s(j['id']),
        storeId: _s(j['store_id']),
        categoryId: j['category_id'] as String?,
        categoryName: _s(j['category_name']),
        sku: _s(j['sku']),
        name: _s(j['name']),
        description: _s(j['description']),
        price: _d(j['price']),
        mrp: _d(j['mrp']),
        unit: _s(j['unit']),
        imageUrl: _s(j['image_url']),
        stock: _i(j['stock']),
        lowStockThreshold: _i(j['low_stock_threshold'] ?? 5),
        shelfLocation: _s(j['shelf_location']),
        isActive: j['is_active'] != false,
      );

  Map<String, dynamic> toJson() => {
        'category_id': categoryId,
        'sku': sku,
        'name': name,
        'description': description,
        'price': price,
        'mrp': mrp,
        'unit': unit,
        'image_url': imageUrl,
        'stock': stock,
        'low_stock_threshold': lowStockThreshold,
        'shelf_location': shelfLocation,
        'is_active': isActive,
      };
}

class Paged<T> {
  Paged(this.items, this.total, this.page, this.limit);

  final List<T> items;
  final int total, page, limit;

  factory Paged.fromJson(Map<String, dynamic> j, T Function(Map<String, dynamic>) f) =>
      Paged(_list(j['items'], f), _i(j['total']), _i(j['page']), _i(j['limit']));
}

class CartItem {
  CartItem({required this.productId, required this.name, required this.unit, required this.imageUrl, required this.price, required this.mrp, required this.quantity, required this.stock, required this.lineTotal, required this.available});

  final String productId, name, unit, imageUrl;
  final double price, mrp, lineTotal;
  final int quantity, stock;
  final bool available;

  factory CartItem.fromJson(Map<String, dynamic> j) => CartItem(
        productId: _s(j['product_id']),
        name: _s(j['name']),
        unit: _s(j['unit']),
        imageUrl: _s(j['image_url']),
        price: _d(j['price']),
        mrp: _d(j['mrp']),
        quantity: _i(j['quantity']),
        stock: _i(j['stock']),
        lineTotal: _d(j['line_total']),
        available: j['available'] == true,
      );
}

class Cart {
  Cart({required this.storeId, required this.storeName, required this.items, required this.itemCount, required this.subtotal, required this.savings, required this.deliveryFee, required this.freeDeliveryThreshold, required this.total, required this.hasUnavailable});

  final String? storeId;
  final String storeName;
  final List<CartItem> items;
  final int itemCount;
  final double subtotal, savings, deliveryFee, freeDeliveryThreshold, total;
  final bool hasUnavailable;

  static final empty = Cart(storeId: null, storeName: '', items: const [], itemCount: 0, subtotal: 0, savings: 0, deliveryFee: 0, freeDeliveryThreshold: 0, total: 0, hasUnavailable: false);

  int quantityOf(String productId) => items.where((i) => i.productId == productId).fold(0, (a, i) => a + i.quantity);

  factory Cart.fromJson(Map<String, dynamic> j) {
    final store = j['store'] as Map?;
    return Cart(
      storeId: store?['id'] as String?,
      storeName: _s(store?['name']),
      items: _list(j['items'], CartItem.fromJson),
      itemCount: _i(j['item_count']),
      subtotal: _d(j['subtotal']),
      savings: _d(j['savings']),
      deliveryFee: _d(j['delivery_fee']),
      freeDeliveryThreshold: _d(j['free_delivery_threshold']),
      total: _d(j['total']),
      hasUnavailable: j['has_unavailable'] == true,
    );
  }
}

class OrderItem {
  OrderItem({required this.id, required this.productId, required this.name, required this.unit, required this.imageUrl, required this.unitPrice, required this.quantity, required this.lineTotal});

  final String id, productId, name, unit, imageUrl;
  final double unitPrice, lineTotal;
  final int quantity;

  factory OrderItem.fromJson(Map<String, dynamic> j) => OrderItem(
        id: _s(j['id']),
        productId: _s(j['product_id']),
        name: _s(j['name']),
        unit: _s(j['unit']),
        imageUrl: _s(j['image_url']),
        unitPrice: _d(j['unit_price']),
        quantity: _i(j['quantity']),
        lineTotal: _d(j['line_total']),
      );
}

class TimelineEntry {
  TimelineEntry(this.status, this.note, this.at);

  final String status, note;
  final DateTime? at;

  factory TimelineEntry.fromJson(Map<String, dynamic> j) => TimelineEntry(_s(j['status']), _s(j['note']), _t(j['created_at']));
}

class Order {
  Order({
    required this.id,
    required this.number,
    required this.status,
    required this.storeId,
    required this.storeName,
    required this.storeLat,
    required this.storeLng,
    required this.customerName,
    required this.subtotal,
    required this.discount,
    required this.deliveryFee,
    required this.tip,
    required this.total,
    required this.refundedAmount,
    required this.couponCode,
    required this.paymentMethod,
    required this.paymentStatus,
    required this.paymentId,
    required this.dropAddress,
    required this.dropLat,
    required this.dropLng,
    required this.subcity,
    required this.notes,
    required this.deliveryOtp,
    required this.etaMinutes,
    required this.promiseAt,
    required this.driverId,
    required this.driverName,
    required this.driverVehicle,
    required this.isDelayed,
    required this.reason,
    required this.placedAt,
    required this.deliveredAt,
    required this.createdAt,
    required this.itemCount,
    required this.items,
    required this.timeline,
    required this.rating,
  });

  final String id, number, status, storeId, storeName, customerName, couponCode, paymentMethod, paymentStatus, paymentId;
  final String dropAddress, subcity, notes, deliveryOtp, driverName, driverVehicle, reason;
  final String? driverId;
  final double storeLat, storeLng, subtotal, discount, deliveryFee, tip, total, refundedAmount, dropLat, dropLng;
  final int etaMinutes, itemCount;
  final DateTime? promiseAt, placedAt, deliveredAt, createdAt;
  final bool isDelayed;
  final List<OrderItem> items;
  final List<TimelineEntry> timeline;
  final int? rating;

  bool get isActive => !const {'delivered', 'cancelled', 'rejected'}.contains(status);

  factory Order.fromJson(Map<String, dynamic> j) {
    final addr = Map<String, dynamic>.from(j['drop_address'] as Map? ?? {});
    return Order(
      id: _s(j['id']),
      number: _s(j['number']),
      status: _s(j['status']),
      storeId: _s(j['store_id']),
      storeName: _s(j['store_name']),
      storeLat: _d(j['store_lat']),
      storeLng: _d(j['store_lng']),
      customerName: _s(j['customer_name']),
      subtotal: _d(j['subtotal']),
      discount: _d(j['discount']),
      deliveryFee: _d(j['delivery_fee']),
      tip: _d(j['tip']),
      total: _d(j['total']),
      refundedAmount: _d(j['refunded_amount']),
      couponCode: _s(j['coupon_code']),
      paymentMethod: _s(j['payment_method']),
      paymentStatus: _s(j['payment_status']),
      paymentId: _s(j['payment_id']),
      dropAddress: [addr['line1'], addr['line2']].where((e) => e != null && '$e'.isNotEmpty).join(', '),
      dropLat: _d(j['drop_lat']),
      dropLng: _d(j['drop_lng']),
      subcity: _s(j['subcity']),
      notes: _s(j['notes']),
      deliveryOtp: _s(j['delivery_otp']),
      etaMinutes: _i(j['eta_minutes']),
      promiseAt: _t(j['promise_at']),
      driverId: j['driver_id'] as String?,
      driverName: _s(j['driver_name']),
      driverVehicle: _s(j['driver_vehicle']),
      isDelayed: j['is_delayed'] == true,
      reason: _s(j['reason']),
      placedAt: _t(j['placed_at']),
      deliveredAt: _t(j['delivered_at']),
      createdAt: _t(j['created_at']),
      itemCount: _i(j['item_count']),
      items: _list(j['items'], OrderItem.fromJson),
      timeline: _list(j['timeline'], TimelineEntry.fromJson),
      rating: (j['rating'] as Map?)?['stars'] as int?,
    );
  }
}

class AppNotification {
  AppNotification({required this.id, required this.type, required this.title, required this.body, required this.data, required this.read, required this.createdAt});

  final String id, type, title, body;
  final Map<String, dynamic> data;
  final bool read;
  final DateTime? createdAt;

  factory AppNotification.fromJson(Map<String, dynamic> j) => AppNotification(
        id: _s(j['id']),
        type: _s(j['type']),
        title: _s(j['title']),
        body: _s(j['body']),
        data: Map<String, dynamic>.from(j['data'] as Map? ?? {}),
        read: j['read_at'] != null,
        createdAt: _t(j['created_at']),
      );
}

class Delivery {
  Delivery({
    required this.id,
    required this.orderId,
    required this.orderNumber,
    required this.customerName,
    required this.storeName,
    required this.storePhone,
    required this.storeAddress,
    required this.storeLat,
    required this.storeLng,
    required this.dropAddress,
    required this.dropLat,
    required this.dropLng,
    required this.subcity,
    required this.itemCount,
    required this.orderTotal,
    required this.distanceKm,
    required this.basePay,
    required this.incentive,
    required this.tip,
    required this.payout,
    required this.status,
    required this.createdAt,
    required this.deliveredAt,
  });

  final String id, orderId, orderNumber, customerName, storeName, storePhone, storeAddress, dropAddress, subcity, status;
  final double storeLat, storeLng, dropLat, dropLng, orderTotal, distanceKm, basePay, incentive, tip, payout;
  final int itemCount;
  final DateTime? createdAt, deliveredAt;

  factory Delivery.fromJson(Map<String, dynamic> j) => Delivery(
        id: _s(j['id']),
        orderId: _s(j['order_id']),
        orderNumber: _s(j['order_number']),
        customerName: _s(j['customer_name']),
        storeName: _s(j['store_name']),
        storePhone: _s(j['store_phone']),
        storeAddress: _s(j['store_address']),
        storeLat: _d(j['store_lat']),
        storeLng: _d(j['store_lng']),
        dropAddress: _s(j['drop_address']),
        dropLat: _d(j['drop_lat']),
        dropLng: _d(j['drop_lng']),
        subcity: _s(j['subcity']),
        itemCount: _i(j['item_count']),
        orderTotal: _d(j['order_total']),
        distanceKm: _d(j['distance_km']),
        basePay: _d(j['base_pay']),
        incentive: _d(j['incentive']),
        tip: _d(j['tip']),
        payout: _d(j['payout']),
        status: _s(j['status']),
        createdAt: _t(j['created_at']),
        deliveredAt: _t(j['delivered_at']),
      );
}

class Offer {
  Offer({required this.id, required this.expiresAt, required this.distanceToStoreKm, required this.delivery});

  final String id;
  final DateTime expiresAt;
  final double distanceToStoreKm;
  final Delivery delivery;

  factory Offer.fromJson(Map<String, dynamic> j) => Offer(
        id: _s(j['id']),
        expiresAt: DateTime.now().add(Duration(seconds: _i(j['expires_in']))),
        distanceToStoreKm: _d(j['distance_to_store_km']),
        delivery: Delivery.fromJson(Map<String, dynamic>.from(j['delivery'] as Map)),
      );
}

class Merchant {
  Merchant({required this.id, required this.businessName, required this.status, required this.statusReason, required this.isOpen, required this.prepMinutes, required this.commissionRate, required this.address, required this.subcity, required this.phone});

  final String id, businessName, status, statusReason, address, subcity, phone;
  final bool isOpen;
  final int prepMinutes;
  final double commissionRate;

  factory Merchant.fromJson(Map<String, dynamic> j) => Merchant(
        id: _s(j['id']),
        businessName: _s(j['business_name']),
        status: _s(j['status']),
        statusReason: _s(j['status_reason']),
        isOpen: j['is_open'] == true,
        prepMinutes: _i(j['prep_minutes']),
        commissionRate: _d(j['commission_rate']),
        address: _s(j['address']),
        subcity: _s(j['subcity']),
        phone: _s(j['phone']),
      );
}
