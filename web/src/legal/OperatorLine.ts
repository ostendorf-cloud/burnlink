// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Apache-2.0

import { defineComponent, type PropType } from 'vue'

import { beginToken, endToken, isTokenOperator, useOperator, type OptionalKey } from './operator'

/**
 * One optional line of the operator block. In the browser it renders its content only when the
 * operator sets the field. In the prerender it renders the content between the begin and the end
 * token of the field, and the server removes the whole line when the field is unset. A render
 * function, not a template: the tokens must touch the content, so no whitespace is left behind.
 */
export default defineComponent({
  name: 'OperatorLine',
  props: { field: { type: String as PropType<OptionalKey>, required: true } },
  setup(props, { slots }) {
    const operator = useOperator()
    return () => {
      if (!operator) return null
      if (isTokenOperator(operator)) {
        return [beginToken(props.field), slots.default?.(), endToken(props.field)]
      }
      return operator[props.field] ? slots.default?.() : null
    }
  },
})
