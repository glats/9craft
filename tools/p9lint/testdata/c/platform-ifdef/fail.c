#include <u.h>
#include <libc.h>

void
main(void)
{
#ifdef __linux__
	print("linux\n");
#endif
#if defined(__APPLE__) && defined(__MACH__)
	print("darwin\n");
#endif
#ifndef _WIN32
	print("not windows\n");
#endif
	exits(0);
}
