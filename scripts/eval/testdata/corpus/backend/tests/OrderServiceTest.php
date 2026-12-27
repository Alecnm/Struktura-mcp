<?php

use App\Billing\OrderService;

final class OrderServiceTest
{
    public function testCalculateDiscount(): void
    {
        $service = new OrderService();
        $service->calculateDiscount(100.0, 'gold');
    }
}
