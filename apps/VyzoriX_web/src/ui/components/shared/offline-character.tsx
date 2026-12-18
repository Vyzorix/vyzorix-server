import { css } from '@emotion/css';

const styles = css({
  display: 'block',
  width: 200,
  height: 160,
  color: 'currentColor',
  '.accent': { color: 'var(--nf-accent, #e08a5b)' },
});

/**
 * Human character shown when the connection drops mid-request.
 *
 * The generic status icons read as "something is broken"; this reads as "you are
 * still here, the wire is not" — which is what actually happened.
 */
export function OfflineCharacter({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 200 160"
      role="img"
      aria-label="A person waiting for their connection to come back"
      className={`${styles}${className ? ` ${className}` : ''}`}
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <title>A person waiting for their connection to come back</title>

      {/* desk line */}
      <path d="M28 132h144" stroke="currentColor" strokeWidth="2" opacity="0.25" />

      {/* body */}
      <path
        d="M78 132v-18c0-11 8-19 18-21l4-1 4 1c10 2 18 10 18 21v18"
        stroke="currentColor"
        strokeWidth="2.5"
      />
      {/* arms reaching to the laptop */}
      <path d="M86 108c-6 5-9 11-9 18" stroke="currentColor" strokeWidth="2.5" />
      <path d="M110 108c6 5 9 11 9 18" stroke="currentColor" strokeWidth="2.5" />

      {/* head */}
      <circle cx="100" cy="72" r="15" stroke="currentColor" strokeWidth="2.5" />
      {/* hair */}
      <path d="M85 70c0-10 7-17 15-17s15 7 15 17" stroke="currentColor" strokeWidth="2.5" />
      {/* calm eyes + small mouth */}
      <path d="M94 71v2M106 71v2" stroke="currentColor" strokeWidth="2.5" />
      <path d="M96 79c2 1.5 6 1.5 8 0" stroke="currentColor" strokeWidth="2" />

      {/* laptop */}
      <path d="M74 132h52" stroke="currentColor" strokeWidth="2.5" />
      <path d="M79 132l4-16h34l4 16" stroke="currentColor" strokeWidth="2.5" />

      {/* dropped connection: cloud with a slash */}
      <g className="accent" stroke="currentColor" strokeWidth="2.5">
        <path d="M128 44c0-6 5-11 11-11 5 0 9 3 10 8 5 0 9 4 9 9s-4 9-9 9h-19c-5 0-9-4-9-9 0-3 1-5 3-7" />
        <path d="M133 36l16 16" />
      </g>

      {/* signal arcs trying to reach the cloud */}
      <path d="M136 74c4-3 9-3 13 0" stroke="currentColor" strokeWidth="2" opacity="0.5" />
      <path d="M133 81c6-5 14-5 20 0" stroke="currentColor" strokeWidth="2" opacity="0.3" />
    </svg>
  );
}
