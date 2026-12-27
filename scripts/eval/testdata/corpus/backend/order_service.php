<?php

namespace App\Billing;

/**
 * Coordinates order creation, totals, promotions, and discount calculation.
 */
final class OrderService
{
    public function __construct(
        private DiscountPolicy $discountPolicy,
    ) {
    }

    /**
     * Calculate the final discount for an order using the active policy.
     */
    public function calculateDiscount(float $subtotal, string $tier): float
    {
        $percentage = $this->discountPolicy->percentageFor($tier);
        $cap = $this->discountPolicy->capForOrder($subtotal);
        return min($subtotal * $percentage, $cap);
    }

    public function finalTotal(float $subtotal, string $tier): float
    {
        return $subtotal - $this->calculateDiscount($subtotal, $tier);
    }
}
