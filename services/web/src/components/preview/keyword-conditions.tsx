'use client'
import { useState } from 'react'
import { FilterChoice, FilterTrigger } from '@/components/common/filter-choice'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
} from '@/components/ui/dropdown-menu'
import type { KeywordRequest } from '@/lib/api/queries'
import { AGES, DEVICES, GENDERS, GEOS } from '@/lib/format'

type Age = keyof typeof AGES
const ages = (Object.keys(AGES) as Age[]).sort((a, b) => Number(a) - Number(b))

/** 조건이 다르면 다른 시계열이다. 여러 개를 고르는 연령은 메뉴를 닫을 때 한 번만 바꾼다. */
export function KeywordConditions({
  request,
  onChange,
}: {
  readonly request: KeywordRequest
  readonly onChange: (request: KeywordRequest) => void
}) {
  if (request.provider === 'GOOGLE')
    return (
      <div className="flex flex-wrap gap-2">
        <FilterChoice
          label="지역"
          value={request.geo ?? 'WW'}
          names={GEOS}
          onChange={geo => onChange({ ...request, geo })}
        />
      </div>
    )
  return (
    <div className="flex flex-wrap gap-2">
      <FilterChoice
        label="기기"
        value={request.device ?? 'all'}
        names={DEVICES}
        onChange={device => onChange({ ...request, device })}
      />
      <FilterChoice
        label="성별"
        value={request.gender ?? 'all'}
        names={GENDERS}
        onChange={gender => onChange({ ...request, gender })}
      />
      <AgeChoice
        key={request.ages?.join() ?? ''}
        value={request.ages ?? []}
        onChange={next =>
          onChange({ ...request, ages: next.length ? next : undefined })
        }
      />
    </div>
  )
}

function AgeChoice({
  value,
  onChange,
}: {
  readonly value: readonly Age[]
  readonly onChange: (value: Age[]) => void
}) {
  const [draft, setDraft] = useState<readonly Age[]>(value)
  // 모두 고른 것은 고르지 않은 것과 같다.
  const normalized = (list: readonly Age[]) =>
    list.length === ages.length ? [] : ages.filter(age => list.includes(age))
  return (
    <DropdownMenu
      onOpenChange={open => {
        if (open) return
        const next = normalized(draft)
        if (next.join() !== value.join()) onChange(next)
      }}
    >
      <FilterTrigger
        label="연령"
        value={value.length ? value.map(age => AGES[age]).join(', ') : '전체'}
      />
      <DropdownMenuContent align="start">
        {ages.map(age => (
          <DropdownMenuCheckboxItem
            key={age}
            checked={draft.includes(age)}
            onSelect={event => event.preventDefault()}
            onCheckedChange={checked =>
              setDraft(
                checked ? [...draft, age] : draft.filter(item => item !== age)
              )
            }
          >
            {AGES[age]}
          </DropdownMenuCheckboxItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
