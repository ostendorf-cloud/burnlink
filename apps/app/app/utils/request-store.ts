// SPDX-License-Identifier: Apache-2.0

// The request links of this browser, in IndexedDB: the only place that can hold a private key that
// no script can read. The old site used the database burnlink-request-links on the same origin, so
// this one has another name.
import type { Bytes } from './crypto'

const DATABASE = 'burnlink-requests'
const STORE = 'requests'

// A record stays for a day after its expiry, so a wrong clock deletes nothing too early.
const KEEP_AFTER_EXPIRY_MS = 24 * 60 * 60 * 1000

export interface RequestRecord {
  id: string
  token: string
  privateKey: CryptoKey
  publicKey: Bytes
  /** Both in milliseconds since 1970. */
  createdAt: number
  expiresAt: number
}

/** isStaleRequest reports whether a record can be removed. */
export function isStaleRequest(expiresAt: number, now: number): boolean {
  return now - expiresAt > KEEP_AFTER_EXPIRY_MS
}

// Runs one operation in its own transaction and resolves once the transaction is complete, so a
// write that resolved is saved.
async function transact<T>(
  mode: IDBTransactionMode,
  operation: (store: IDBObjectStore) => IDBRequest<T>,
): Promise<T> {
  const database = await new Promise<IDBDatabase>((resolve, reject) => {
    const open = indexedDB.open(DATABASE, 1)
    open.onupgradeneeded = () => open.result.createObjectStore(STORE, { keyPath: 'id' })
    open.onsuccess = () => resolve(open.result)
    open.onerror = () => reject(open.error)
  })
  try {
    return await new Promise<T>((resolve, reject) => {
      const transaction = database.transaction(STORE, mode)
      const request = operation(transaction.objectStore(STORE))
      transaction.oncomplete = () => resolve(request.result)
      transaction.onabort = () => reject(transaction.error)
    })
  } finally {
    database.close()
  }
}

export async function saveRequest(record: RequestRecord): Promise<void> {
  await transact('readwrite', (store) => store.put(record))
}

export async function deleteRequest(id: string): Promise<void> {
  await transact('readwrite', (store) => store.delete(id))
}

/** listRequests returns the records, newest first, and removes the stale ones. */
export async function listRequests(now: number = Date.now()): Promise<RequestRecord[]> {
  const records = await transact<RequestRecord[]>('readonly', (store) => store.getAll())
  const kept: RequestRecord[] = []
  for (const record of records) {
    if (isStaleRequest(record.expiresAt, now)) await deleteRequest(record.id)
    else kept.push(record)
  }
  return kept.sort((a, b) => b.createdAt - a.createdAt)
}
