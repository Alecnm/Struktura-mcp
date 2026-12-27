<?php

namespace App\Payments;

interface PaymentGateway
{
    public function charge(string $token, int $amountCents): string;
}
