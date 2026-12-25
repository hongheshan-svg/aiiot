// What every device panel receives; `changed` asks the page to read the device
// again, `removed` says it is gone.
import type { Device, Product } from '@/api/types'

export interface PanelProps {
  device: Device
  product: Product
  parent: Device | null
}
