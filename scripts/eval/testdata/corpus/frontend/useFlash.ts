export interface FlashItem {
  type: string
  message: string
}

export function useFlash() {
  const items: FlashItem[] = []
  return {
    items,
    dismiss(index: number) {
      items.splice(index, 1)
    },
  }
}
