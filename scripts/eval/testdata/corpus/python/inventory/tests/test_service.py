from inventory.models import InventoryItem
from inventory.repository import MemoryInventoryRepository
from inventory.service import InventoryService


def test_reserve_updates_inventory() -> None:
    repository = MemoryInventoryRepository()
    repository.save(InventoryItem(sku="sku-1", quantity=5))
    service = InventoryService(repository)
    item = service.reserve("sku-1", 2)
    assert item.available() == 3
