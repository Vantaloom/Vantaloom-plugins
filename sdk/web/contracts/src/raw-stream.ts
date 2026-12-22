// 16-byte fixed-header zero-copy RawStream binary framing & 4-tier QoS scheduler for TypeScript / Browser.
// Wire-identical to Go `vantaloom.dev/proto/rawstream`.

export const RAW_HEADER_SIZE = 16
export const RAW_MAGIC_BYTE = 0x56 // 'V'
export const RAW_PROTOCOL_VERSION = 0x01
export const DEFAULT_MAX_RAW_PAYLOAD_BYTES = 4 * 1024 * 1024 // 4 MiB

/** Wire 2-bit QoS priority (0 = highest urgency P0, 3 = lowest urgency P3 bulk). */
export const RawQosPriority = {
  P0_INTERACTIVE: 0,
  P1_CONTROL: 1,
  P2_THROUGHPUT: 2,
  P3_BULK: 3,
} as const
export type RawQosPriority = (typeof RawQosPriority)[keyof typeof RawQosPriority]

export const RawFrameType = {
  DATA: 0x01,
  OPEN: 0x02,
  ACK: 0x03,
  CLOSE: 0x04,
  RESET: 0x05,
  PING: 0x06,
  PONG: 0x07,
} as const
export type RawFrameType = (typeof RawFrameType)[keyof typeof RawFrameType]

export const RawFrameFlags = {
  NONE: 0x00,
  FIN: 0x01,
  COMPRESSED_ZSTD: 0x02,
  URGENT: 0x04,
} as const

export interface RawFrameHeader {
  qos: RawQosPriority
  type: RawFrameType
  flags: number
  streamId: number
  seqOrAck: number
  payloadLen: number
}

export interface RawFrame extends RawFrameHeader {
  payload: Uint8Array
}

export class RawStreamProtocolError extends Error {
  readonly code: "INVALID_MAGIC" | "UNSUPPORTED_VERSION" | "INVALID_TYPE" | "PAYLOAD_TOO_LARGE"

  constructor(
    code: "INVALID_MAGIC" | "UNSUPPORTED_VERSION" | "INVALID_TYPE" | "PAYLOAD_TOO_LARGE",
    message: string
  ) {
    super(message)
    this.name = "RawStreamProtocolError"
    this.code = code
  }
}

const EMPTY_BYTES = new Uint8Array(0)

export function encodeRawHeaderInto(target: Uint8Array, offset: number, header: RawFrameHeader): void {
  const view = new DataView(target.buffer, target.byteOffset + offset, RAW_HEADER_SIZE)
  view.setUint8(0, RAW_MAGIC_BYTE)
  view.setUint8(1, RAW_PROTOCOL_VERSION)
  view.setUint8(2, ((header.qos & 0x03) << 6) | (header.type & 0x3f))
  view.setUint8(3, header.flags & 0xff)
  view.setUint32(4, header.streamId >>> 0, false)
  view.setUint32(8, header.seqOrAck >>> 0, false)
  view.setUint32(12, header.payloadLen >>> 0, false)
}

export function encodeRawFrame(
  header: Omit<RawFrameHeader, "payloadLen">,
  payload: Uint8Array = EMPTY_BYTES
): Uint8Array {
  const out = new Uint8Array(RAW_HEADER_SIZE + payload.byteLength)
  encodeRawHeaderInto(out, 0, { ...header, payloadLen: payload.byteLength })
  if (payload.byteLength > 0) {
    out.set(payload, RAW_HEADER_SIZE)
  }
  return out
}

export function decodeRawHeader(
  bytes: Uint8Array,
  offset = 0,
  maxPayloadBytes = DEFAULT_MAX_RAW_PAYLOAD_BYTES
): RawFrameHeader {
  const magic = bytes[offset]!
  if (magic !== RAW_MAGIC_BYTE) {
    throw new RawStreamProtocolError("INVALID_MAGIC", `Invalid RawStream magic: 0x${magic.toString(16)}`)
  }
  const version = bytes[offset + 1]!
  if (version !== RAW_PROTOCOL_VERSION) {
    throw new RawStreamProtocolError("UNSUPPORTED_VERSION", `Unsupported RawStream version: ${version}`)
  }
  const qosAndType = bytes[offset + 2]!
  const qos = ((qosAndType >> 6) & 0x03) as RawQosPriority
  const type = (qosAndType & 0x3f) as RawFrameType
  if (type < RawFrameType.DATA || type > RawFrameType.PONG) {
    throw new RawStreamProtocolError("INVALID_TYPE", `Invalid RawStream frame type: 0x${type.toString(16)}`)
  }
  const flags = bytes[offset + 3]!
  const view = new DataView(bytes.buffer, bytes.byteOffset + offset, RAW_HEADER_SIZE)
  const streamId = view.getUint32(4, false)
  const seqOrAck = view.getUint32(8, false)
  const payloadLen = view.getUint32(12, false)
  if (payloadLen > maxPayloadBytes) {
    throw new RawStreamProtocolError(
      "PAYLOAD_TOO_LARGE",
      `RawStream payload ${payloadLen} exceeds max ${maxPayloadBytes}`
    )
  }
  return { qos, type, flags, streamId, seqOrAck, payloadLen }
}

/**
 * Streaming deframer for WebSocket / ReadableStream chunks.
 * Fast path: when a full frame resides inside the incoming `chunk`, `payload` is sliced via
 * `chunk.subarray(...)` with ZERO memory copy. Allocation occurs only when a frame straddles chunk boundaries.
 */
export class RawStreamDecoder {
  private readonly maxPayloadBytes: number
  private readonly headerScratch = new Uint8Array(RAW_HEADER_SIZE)
  private headerBytesFilled = 0
  private activeHeader: RawFrameHeader | null = null
  private payloadScratch: Uint8Array | null = null
  private payloadBytesFilled = 0

  constructor(maxPayloadBytes = DEFAULT_MAX_RAW_PAYLOAD_BYTES) {
    this.maxPayloadBytes = maxPayloadBytes
  }

  reset(): void {
    this.headerBytesFilled = 0
    this.activeHeader = null
    this.payloadScratch = null
    this.payloadBytesFilled = 0
  }

  push(chunk: Uint8Array, onFrame: (frame: RawFrame) => void): void {
    let offset = 0
    const end = chunk.byteLength

    while (offset < end) {
      if (this.activeHeader === null) {
        // Zero-copy header fast path when 16+ bytes are contiguous in `chunk` and no partial header is buffered
        if (this.headerBytesFilled === 0 && end - offset >= RAW_HEADER_SIZE) {
          const hdr = decodeRawHeader(chunk, offset, this.maxPayloadBytes)
          offset += RAW_HEADER_SIZE
          if (hdr.payloadLen === 0) {
            onFrame({ ...hdr, payload: EMPTY_BYTES })
            continue
          }
          if (end - offset >= hdr.payloadLen) {
            const view = chunk.subarray(offset, offset + hdr.payloadLen)
            offset += hdr.payloadLen
            onFrame({ ...hdr, payload: view })
            continue
          }
          this.activeHeader = hdr
          this.payloadScratch = new Uint8Array(hdr.payloadLen)
          this.payloadBytesFilled = 0
          continue
        }

        const needHdr = RAW_HEADER_SIZE - this.headerBytesFilled
        const takeHdr = Math.min(needHdr, end - offset)
        this.headerScratch.set(chunk.subarray(offset, offset + takeHdr), this.headerBytesFilled)
        this.headerBytesFilled += takeHdr
        offset += takeHdr

        if (this.headerBytesFilled < RAW_HEADER_SIZE) {
          return
        }
        const hdr = decodeRawHeader(this.headerScratch, 0, this.maxPayloadBytes)
        this.headerBytesFilled = 0
        if (hdr.payloadLen === 0) {
          onFrame({ ...hdr, payload: EMPTY_BYTES })
          continue
        }
        // Check if entire payload is already contiguous in remaining chunk
        if (end - offset >= hdr.payloadLen) {
          const view = chunk.subarray(offset, offset + hdr.payloadLen)
          offset += hdr.payloadLen
          onFrame({ ...hdr, payload: view })
          continue
        }
        this.activeHeader = hdr
        this.payloadScratch = new Uint8Array(hdr.payloadLen)
        this.payloadBytesFilled = 0
      }

      const hdr = this.activeHeader!
      const dst = this.payloadScratch!
      const needBody = hdr.payloadLen - this.payloadBytesFilled
      const takeBody = Math.min(needBody, end - offset)
      dst.set(chunk.subarray(offset, offset + takeBody), this.payloadBytesFilled)
      this.payloadBytesFilled += takeBody
      offset += takeBody

      if (this.payloadBytesFilled === hdr.payloadLen) {
        this.activeHeader = null
        this.payloadScratch = null
        this.payloadBytesFilled = 0
        onFrame({ ...hdr, payload: dst })
      }
    }
  }
}

/**
 * 4-tier QoS outbound scheduler for browser/Node transports.
 * Guarantees P0_INTERACTIVE frames always preempt queued P1/P2/P3 frames, while weighted bursts
 * (8:4:1 across P1:P2:P3) prevent lower tiers from starving forever.
 */
export class PriorityFrameQueue<T> {
  private readonly queues: [T[], T[], T[], T[]] = [[], [], [], []]
  private readonly heads: [number, number, number, number] = [0, 0, 0, 0]
  private readonly maxPerTier: number
  private readonly weights = [0, 8, 4, 1] as const
  private cursorTier: 1 | 2 | 3 = 1
  private burstLeft = 8

  constructor(maxPerTier = 2048) {
    this.maxPerTier = maxPerTier
  }

  sizeOf(tier: RawQosPriority): number {
    return this.queues[tier].length - this.heads[tier]
  }

  get size(): number {
    return (
      this.sizeOf(RawQosPriority.P0_INTERACTIVE) +
      this.sizeOf(RawQosPriority.P1_CONTROL) +
      this.sizeOf(RawQosPriority.P2_THROUGHPUT) +
      this.sizeOf(RawQosPriority.P3_BULK)
    )
  }

  enqueue(tier: RawQosPriority, item: T): boolean {
    const limit = tier === RawQosPriority.P0_INTERACTIVE ? this.maxPerTier * 2 : this.maxPerTier
    if (this.sizeOf(tier) >= limit) {
      return false
    }
    this.queues[tier].push(item)
    return true
  }

  dequeue(): T | undefined {
    if (this.sizeOf(RawQosPriority.P0_INTERACTIVE) > 0) {
      return this.shiftTier(RawQosPriority.P0_INTERACTIVE)
    }
    for (let scanned = 0; scanned < 6; scanned++) {
      const t = this.cursorTier
      if (this.sizeOf(t) > 0 && this.burstLeft > 0) {
        const out = this.shiftTier(t)
        this.burstLeft--
        if (this.burstLeft === 0) {
          this.advanceTier()
        }
        return out
      }
      this.advanceTier()
    }
    return undefined
  }

  clear(): void {
    for (let t = 0 as RawQosPriority; t < 4; t = (t + 1) as RawQosPriority) {
      this.queues[t].length = 0
      this.heads[t] = 0
    }
    this.cursorTier = 1
    this.burstLeft = this.weights[1]
  }

  private advanceTier(): void {
    this.cursorTier = ((this.cursorTier % 3) + 1) as 1 | 2 | 3
    this.burstLeft = this.weights[this.cursorTier]
  }

  private shiftTier(tier: RawQosPriority): T {
    const q = this.queues[tier]
    const h = this.heads[tier]
    const item = q[h]!
    q[h] = undefined as unknown as T
    const nextHead = h + 1
    if (nextHead >= q.length) {
      q.length = 0
      this.heads[tier] = 0
    } else if (nextHead >= 256 && nextHead * 2 >= q.length) {
      q.splice(0, nextHead)
      this.heads[tier] = 0
    } else {
      this.heads[tier] = nextHead
    }
    return item
  }
}

/**
 * Normalizes all `\r\n` and bare `\r` line endings into `\n` in a single pass
 * (returns the original string reference with zero allocation when no `\r` is present).
 * Aligns with FRONTEND-NOTES.md §2.3 so pretext line-height prediction matches DOM 1px-exact.
 */
export function normalizeLineEndings(input: string): string {
  if (input.indexOf("\r") === -1) return input
  return input.replace(/\r\n?/g, "\n")
}
