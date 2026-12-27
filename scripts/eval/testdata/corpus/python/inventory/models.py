from dataclasses import dataclass


@dataclass
class InventoryItem:
    sku: str
    quantity: int
    reserved: int = 0

    def available(self) -> int:
        return self.quantity - self.reserved
