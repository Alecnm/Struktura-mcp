import { useFlash } from './useFlash'

test('useFlash dismisses an item', () => {
  const flash = useFlash()
  flash.dismiss(0)
})
