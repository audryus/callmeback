import { GithubIcon } from './BrandIcons'
import { m } from '../lib/i18n'

export const repoURL = 'https://github.com/audryus/callmeback'

// RepoLink is the GitHub icon in the top bars, linking to the source code.
// Phones hide it (index.css): their top bars have no room left.
export function RepoLink() {
  return (
    <a href={repoURL} className="btn btn-ghost repo-link" aria-label={m.source_code()} title={m.source_code()}>
      <GithubIcon width={18} height={18} />
    </a>
  )
}
