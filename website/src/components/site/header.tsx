import { Link } from "@tanstack/react-router";

import { buttonVariants } from "@/components/ui/button-variants";
import { repoUrl } from "@/lib/site";

import { GitHubIcon } from "./github-icon";
import { Logo } from "./logo";
import { ThemeToggle } from "./theme";

export function Header() {
  return (
    <header className="bg-background/80 sticky top-0 z-40 border-b backdrop-blur-lg">
      <div className="mx-auto flex h-14 max-w-6xl items-center gap-2 px-6">
        <Link to="/" className="me-auto rounded-md" aria-label="YT Music Player home">
          <Logo />
        </Link>
        <Link to="/" hash="install" className={buttonVariants({ variant: "ghost" })}>
          Install
        </Link>
        <ThemeToggle />
        <a
          href={repoUrl}
          target="_blank"
          rel="noopener noreferrer"
          aria-label="GitHub"
          className={buttonVariants({ variant: "ghost", size: "icon" })}
        >
          <GitHubIcon className="size-4" />
        </a>
      </div>
    </header>
  );
}
