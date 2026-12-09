import { Link, Navigate } from 'react-router'
import { homeFor, useMe } from '../auth/useMe'
import { useTitle } from '../components/hooks'
import logo from '../assets/landing/logo.svg'
import arrowRight from '../assets/landing/arrow-right.svg'
import arrowRightWhite from '../assets/landing/arrow-right-white.svg'
import apple from '../assets/landing/apple.svg'
import googlePlay from '../assets/landing/google-play.svg'
import macbook from '../assets/landing/macbook.webp'
import screen from '../assets/landing/screen.webp'
import platform from '../assets/landing/platform.webp'

// Landing is the Figma "Landing Page" (node 6418:11594): the top bar,
// the headline, the app badges and the laptop showing the dashboard.
//
// From lg up, the hero is laid out like the 1440 × 801 Figma frame and
// scales with the window: sizes are in container-width units, where
// 1cqw = 1% of the hero's width, so 14.4px in Figma = 1cqw. Below lg it
// stacks: headline, badges, then the laptop.
//
// Signed-in visitors go straight to their home page.
export default function Landing() {
  const { data: user, isPending } = useMe()
  useTitle('We automate salary partitions')
  if (user) return <Navigate to={homeFor(user)} replace />
  if (isPending) return null
  return <LandingScene />
}

// LandingScene is the page itself. The sign-in and sign-up screens show it
// dimmed behind their card, as the Figma overlays do; as a backdrop it is
// inert and hidden from screen readers, so it can't be focused or read.
export function LandingScene({ backdrop = false }: { backdrop?: boolean }) {
  const Main = backdrop ? 'div' : 'main'
  return (
    <div className="bg-landing flex min-h-screen flex-col overflow-hidden text-white"
      inert={backdrop || undefined} aria-hidden={backdrop || undefined}>
      {!backdrop && (
        <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-50 focus:rounded-lg focus:bg-white focus:px-4 focus:py-2 focus:text-ink">
          Skip to main content
        </a>
      )}
      <TopBar />
      <Main id={backdrop ? undefined : 'main'} className="relative flex-1 @container">
        {/* Below lg the hero stacks; from lg it's the Figma frame, scaled. */}
        <div className="relative lg:h-[55.625cqw]">
          <div className="relative z-10 flex flex-col gap-8 px-5 pt-10 sm:px-10 lg:absolute lg:left-[3.889cqw] lg:top-[11.806cqw] lg:w-[34.236cqw] lg:gap-[2.292cqw] lg:p-0">
            <Headline className="max-w-[493px] text-[44px] leading-[1.05] sm:text-[56px] lg:max-w-none lg:text-[4.861cqw] lg:leading-[4.236cqw]" />
            <Badges />
          </div>
          <div className="relative -mt-[12%] w-[160%] -translate-x-[22%] lg:absolute lg:left-[5.556cqw] lg:top-[-10.764cqw] lg:mt-0 lg:w-[110.903cqw] lg:translate-x-0">
            <Mockup />
          </div>
          {/* The dark glow that fades the laptop's base into the page. */}
          <div aria-hidden="true"
            className="absolute left-[68.056cqw] top-[34.514cqw] hidden size-[50cqw] -translate-x-1/2 rounded-full bg-[#121212cc] blur-[6.74cqw] lg:block" />
        </div>
      </Main>
    </div>
  )
}

function TopBar() {
  return (
    <header className="sticky top-0 z-20 flex items-center justify-between gap-4 px-5 py-4 sm:px-[50px] sm:py-[21px]">
      <Link to="/" className="flex w-[240px] items-center gap-[9px] rounded-lg focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-400">
        <img src={logo} alt="" width={30} height={30} className="size-[30px]" />
        <span className="text-base font-medium">Paysplit</span>
      </Link>
      <nav aria-label="About" className="hidden items-center gap-10 text-base text-[#faf9f6] md:flex">
        <a href="https://github.com/OlayiwolaSherrifSalawu/PaySplit#readme" target="_blank" rel="noreferrer"
          className="leading-6 hover:text-white hover:underline focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-400">
          About PaySplit<span className="sr-only"> (opens on GitHub)</span>
        </a>
        <span className="leading-6" aria-disabled="true" title="Coming soon">Blog<span className="sr-only"> (coming soon)</span></span>
        <span className="leading-6" aria-disabled="true" title="Coming soon">Contact<span className="sr-only"> (coming soon)</span></span>
      </nav>
      <div className="flex items-center gap-2 sm:w-[240px] sm:justify-between sm:gap-0">
        <Link to="/login" className="flex h-12 items-center gap-2 rounded-xl px-3 text-sm hover:bg-white/10 focus:outline-none focus-visible:ring-2 focus-visible:ring-brand-400 sm:h-[60px] sm:px-4">
          Login <img src={arrowRight} alt="" width={16} height={16} className="size-4" />
        </Link>
        <Link to="/register" className="flex h-12 items-center gap-2 whitespace-nowrap rounded-xl bg-[#33a7f5] px-4 text-[13.846px] leading-[1.3] hover:bg-[#1d93e3] focus:outline-none focus-visible:ring-2 focus-visible:ring-white sm:h-[60px]">
          Get Started <img src={arrowRightWhite} alt="" width={16} height={16} className="size-4" />
        </Link>
      </div>
    </header>
  )
}

function Headline({ className }: { className: string }) {
  return (
    <h1 className={`font-['Arimo',Arial,Helvetica,sans-serif] font-normal ${className}`}>
      We automate salary partitions that ignite financial clarity.
    </h1>
  )
}

// Badges are the Figma "Download our Mobile App" buttons. There is no mobile
// app yet, so they're shown as in the design but aren't links.
function Badges() {
  const badge = 'flex h-[58.5px] items-center justify-center gap-1.5 rounded-[20px] bg-[#121212] px-5 py-2.5'
  return (
    <ul aria-label="Mobile apps (coming soon)" className="flex gap-2">
      <li className={`${badge} w-[178px]`} title="Coming soon">
        <img src={apple} alt="" width={23.58} height={28} className="h-7 w-[23.6px]" />
        <span className="flex w-[100px] flex-col">
          <span className="text-[11px] leading-[1.3] text-[#b3b3b3]">Download on the</span>
          <span className="text-base font-medium leading-[1.5]">App Store</span>
        </span>
      </li>
      <li className={`${badge} w-[173px] px-2.5`} title="Coming soon">
        <img src={googlePlay} alt="" width={21.64} height={24} className="h-6 w-[21.6px]" />
        <span className="flex w-[100px] flex-col">
          <span className="text-[11px] leading-[1.3] text-[#b3b3b3]">Download on the</span>
          <span className="text-base font-medium leading-[1.5]">Google play</span>
        </span>
      </li>
    </ul>
  )
}

// Mockup is the Figma "MacBook #13" frame (1597 × 1197.75): the laptop, the
// dashboard on its screen, and the platform it stands on. Positions are
// percentages of that frame, so it keeps its proportions at any width.
function Mockup() {
  return (
    <div className="relative aspect-[1597/1197.75] w-full">
      <img src={macbook} alt="" width={1009} height={613}
        className="absolute left-[11.917%] top-[27.067%] h-[51.178%] w-[63.2%] max-w-none object-cover" />
      <img src={screen} alt="The PaySplit dashboard on a laptop" width={651} height={560}
        className="absolute left-[33.45%] top-[28.044%] h-[46.778%] w-[40.767%] max-w-none object-cover" />
      <img src={platform} alt="" width={1597} height={372}
        className="absolute left-0 top-[68.911%] h-[31.089%] w-full max-w-none object-cover" />
    </div>
  )
}
