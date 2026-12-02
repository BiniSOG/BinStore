import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

final _money = NumberFormat('#,##0.00', 'en_US');

/// Formats an amount in Ethiopian Birr.
String etb(num v) => '${_money.format(v)} ETB';

String shortDateTime(DateTime? d) => d == null ? '—' : DateFormat('d MMM, HH:mm').format(d);
String shortDate(DateTime? d) => d == null ? '—' : DateFormat('d MMM yyyy').format(d);
String timeOnly(DateTime? d) => d == null ? '—' : DateFormat('HH:mm').format(d);

/// Customer-facing order status labels (PRD flow).
const orderStatusLabels = {
  'pending_payment': 'Awaiting payment',
  'placed': 'Order placed',
  'confirmed': 'Confirmed',
  'packed': 'Packed',
  'driver_assigned': 'Driver assigned',
  'on_the_way': 'On the way',
  'delivered': 'Delivered',
  'cancelled': 'Cancelled',
  'rejected': 'Rejected by store',
};

Color statusColor(String s) => switch (s) {
      'delivered' || 'approved' || 'succeeded' || 'completed' => const Color(0xFF0B7A3E),
      'cancelled' || 'rejected' || 'failed' || 'suspended' => const Color(0xFFD92D20),
      'pending_payment' || 'pending' => const Color(0xFFF79009),
      'on_the_way' || 'picked_up' => const Color(0xFFEA580C),
      _ => const Color(0xFF3E63DD),
    };

String humanize(String s) => s.isEmpty ? s : (s[0].toUpperCase() + s.substring(1)).replaceAll('_', ' ');
