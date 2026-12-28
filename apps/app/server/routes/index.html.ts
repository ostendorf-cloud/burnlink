// SPDX-License-Identifier: Apache-2.0

import { displayName } from '../../shared/brand'

export default defineEventHandler((event) => startPageFor(event, displayName))
