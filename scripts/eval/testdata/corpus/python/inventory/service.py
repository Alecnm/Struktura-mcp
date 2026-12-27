from .models import InventoryItem
from .repository import InventoryRepository


class InsufficientStockError(Exception):
    pass


class InventoryService:
    def __init__(self, repository: InventoryRepository) -> None:
        self.repository = repository

    def reserve(self, sku: str, quantity: int) -> InventoryItem:
        item = self.repository.get(sku)
        if item is None or item.available() < quantity:
            raise InsufficientStockError(sku)
        item.reserved += quantity
        self.repository.save(item)
        return item

    def release(self, sku: str, quantity: int) -> InventoryItem:
        item = self.repository.get(sku)
        if item is None:
            raise InsufficientStockError(sku)
        item.reserved = max(0, item.reserved - quantity)
        self.repository.save(item)
        return item
