<?php

namespace App\Billing;

/**
 * Applies promotional and contractual discounts for customer repair orders.
 */
interface DiscountPolicy
{
    public function percentageFor(string $customerTier): float;
    public function capForOrder(float $subtotal): float;
}
