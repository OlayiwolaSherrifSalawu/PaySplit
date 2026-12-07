import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'

// Unmount whatever each test rendered. Testing Library only does this
// automatically when Vitest globals are enabled, which they aren't here.
afterEach(() => cleanup())
