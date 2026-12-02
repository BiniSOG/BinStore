import 'package:binstore_core/binstore_core.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  test('Product stock flags', () {
    Product p(int stock) => Product.fromJson({'id': '1', 'store_id': 's', 'name': 'Milk', 'price': 65, 'mrp': 70, 'stock': stock, 'low_stock_threshold': 5});
    expect(p(0).inStock, isFalse);
    expect(p(3).lowStock, isTrue);
    expect(p(10).lowStock, isFalse);
    expect(p(10).discountPct, 7);
  });

  test('Cart quantity lookup', () {
    final cart = Cart.fromJson({
      'store': {'id': 's1', 'name': 'Bole'},
      'items': [
        {'product_id': 'a', 'quantity': 2, 'price': 10, 'available': true},
      ],
      'item_count': 2,
      'subtotal': 20,
    });
    expect(cart.quantityOf('a'), 2);
    expect(cart.quantityOf('b'), 0);
  });

  test('ETB formatting', () => expect(etb(1234.5), '1,234.50 ETB'));
}
