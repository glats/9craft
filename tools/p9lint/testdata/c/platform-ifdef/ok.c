#include <u.h>
#include <libc.h>

void
main(void)
{
#ifdef PLAN9_DEBUG
	print("debug\n");
#endif
	exits(0);
}
