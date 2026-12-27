from typing import Protocol

from .models import InventoryItem


class InventoryRepository(Protocol):
    def get(self, sku: str) -> InventoryItem | None: ...

    def save(self, item: InventoryItem) -> None: ...


class MemoryInventoryRepository:
    def __init__(self) -> None:
        self._items: dict[str, InventoryItem] = {}

    def get(self, sku: str) -> InventoryItem | None:
        return self._items.get(sku)

    def save(self, item: InventoryItem) -> None:
        self._items[item.sku] = item
