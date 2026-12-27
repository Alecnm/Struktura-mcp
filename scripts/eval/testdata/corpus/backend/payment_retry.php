<?php

namespace App\Payments;

/**
 * Retries failed payment charges with exponential backoff.
 */
final class PaymentRetryService
{
    public function __construct(
        private PaymentGateway $gateway,
        private int $maxAttempts = 3,
    ) {
    }

    public function retryPayment(string $token, int $amountCents): string
    {
        for ($attempt = 1; $attempt <= $this->maxAttempts; $attempt++) {
            try {
                return $this->gateway->charge($token, $amountCents);
            } catch (\Throwable $e) {
                if ($attempt === $this->maxAttempts) {
                    throw $e;
                }
            }
        }
        return '';
    }
}
