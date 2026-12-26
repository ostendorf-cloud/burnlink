// SPDX-License-Identifier: Apache-2.0

/** True when the files of the first page did not load, so the address is still the one asked for. */
export const useLoadFailed = () => useState('load-failed', () => false)
