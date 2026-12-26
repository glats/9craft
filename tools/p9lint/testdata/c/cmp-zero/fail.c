#include <u.h>
#include <libc.h>

int
same(char *a, char *b, char *c, int n)
{
	if(!strcmp(a, b))
		return 1;
	if(strcmp(a, c) && n > 0)
		return 2;
	if(memcmp(a, b, n))
		return 3;
	while(strcmp(a, b))
		return 4;
	return 0;
}
