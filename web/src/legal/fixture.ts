// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { OPERATOR_KEY, type Operator } from './operator'

// The operator every test names. The values are invented. None of them is a real person, address
// or number, so a test never depends on the deployment's own facts.

/** An operator with every value the pages print. */
export const FIXTURE_OPERATOR: Operator = {
  name: 'Fixture Operator GmbH',
  street: 'Fixture Street 1',
  postalCode: '12345',
  city: 'Fixtureville',
  email: 'operator@fixture.test',
  country: 'Fixtureland',
  phone: '+00 123 456789',
  vatId: 'XX123456789',
}

/** The operator with only the required values: every optional line is left out. */
export const REQUIRED_ONLY_OPERATOR: Operator = {
  name: FIXTURE_OPERATOR.name,
  street: FIXTURE_OPERATOR.street,
  postalCode: FIXTURE_OPERATOR.postalCode,
  city: FIXTURE_OPERATOR.city,
  email: FIXTURE_OPERATOR.email,
}

/** The `global.provide` of a mounted legal page, with no operator when null. */
export function provideOperator(operator: Operator | null = FIXTURE_OPERATOR) {
  return { [OPERATOR_KEY as symbol]: operator }
}
