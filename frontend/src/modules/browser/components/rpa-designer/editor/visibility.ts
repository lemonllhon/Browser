import { configToBool, configToText, recordFromUnknown } from '../model/configValue'
import type { WorkflowNode, WorkflowNodeConfig } from '../model/types'
import type { ConfigFieldVisiblePredicate, ConfigFieldVisibleSchema } from './types'

export function withConfigFieldVisibleSchema(predicate: (config: WorkflowNodeConfig, node: WorkflowNode) => boolean, schema: ConfigFieldVisibleSchema): ConfigFieldVisiblePredicate {
  const next = predicate as ConfigFieldVisiblePredicate
  next._schema = schema
  return next
}

export function configFieldVisibleEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => typeof expected === 'boolean' ? configToBool(config[key]) === expected : configToText(config[key]) === String(expected), { op: 'equals', key, value: expected })
}

export function configFieldVisibleEmptyOrEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => {
    const text = configToText(config[key]).trim()
    return !text || text === String(expected)
  }, { op: 'emptyOrEquals', key, value: expected })
}

export function configFieldVisibleNotEquals(key: string, expected: string | number | boolean): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => typeof expected === 'boolean' ? configToBool(config[key]) !== expected : configToText(config[key]) !== String(expected), { op: 'notEquals', key, value: expected })
}

export function configFieldVisibleIn(key: string, expected: string[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => expected.includes(configToText(config[key])), { op: 'in', key, values: expected })
}

export function configFieldVisibleNotIn(key: string, expected: string[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => !expected.includes(configToText(config[key])), { op: 'notIn', key, values: expected })
}

export function configFieldVisibleBool(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => configToBool(config[key]), { op: 'bool', key })
}

export function configFieldVisibleNotBool(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => !configToBool(config[key]), { op: 'notBool', key })
}

export function configFieldVisibleEmpty(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => !configToText(config[key]).trim(), { op: 'empty', key })
}

export function configFieldVisibleHasObject(key: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(config => Object.keys(recordFromUnknown(config[key])).length > 0, { op: 'hasObject', key })
}

export function configFieldVisibleNever(description: string): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(() => false, { op: 'custom', description })
}

export function configFieldsAll(...predicates: ConfigFieldVisiblePredicate[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(
    (config, node) => predicates.every(predicate => predicate(config, node)),
    { op: 'all', conditions: predicates.map(predicate => predicate._schema || { op: 'custom', description: '未命名可见条件' }) },
  )
}

export function configFieldsAny(...predicates: ConfigFieldVisiblePredicate[]): ConfigFieldVisiblePredicate {
  return withConfigFieldVisibleSchema(
    (config, node) => predicates.some(predicate => predicate(config, node)),
    { op: 'any', conditions: predicates.map(predicate => predicate._schema || { op: 'custom', description: '未命名可见条件' }) },
  )
}
