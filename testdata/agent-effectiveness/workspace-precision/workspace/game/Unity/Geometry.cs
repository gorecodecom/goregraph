using UnityEngine;

public class Geometry
{
    public bool Clip(Plane value) => value.distance > 0;
}
